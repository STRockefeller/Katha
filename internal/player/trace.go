package player

import (
	"errors"
	"slices"
	"sync/atomic"

	"katha/internal/game"
	"katha/internal/llm"
)

var traceSequence atomic.Uint64

type TraceEvent struct {
	Kind       string         `json:"kind"`
	Invocation uint64         `json:"invocation"`
	Revision   uint64         `json:"revision"`
	PlayerID   string         `json:"player_id"`
	Phase      game.Phase     `json:"phase"`
	Attempt    int            `json:"attempt,omitempty"`
	Purpose    string         `json:"purpose,omitempty"`
	Status     string         `json:"status,omitempty"`
	Error      string         `json:"error,omitempty"`
	Code       string         `json:"code,omitempty"`
	Request    *llm.Request   `json:"request,omitempty"`
	Response   *llm.Result    `json:"response,omitempty"`
	HTTP       *llm.HTTPTrace `json:"http,omitempty"`
	Command    *game.Command  `json:"command,omitempty"`
}

func traceProblem(e *TraceEvent, err error) {
	if err == nil {
		e.Status = "passed"
		return
	}
	e.Status = "failed"
	e.Error = err.Error()
	var problem *outputError
	if errors.As(err, &problem) {
		e.Code = problem.code
	}
}
func commandForTrace(c game.Command) *game.Command {
	c.Character.Answers = slices.Clone(c.Character.Answers)
	c.PublicEntities = slices.Clone(c.PublicEntities)
	return &c
}
