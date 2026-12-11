package game

import (
	"fmt"
	"math"
	"math/rand"
	"slices"
)

// PlayOptions belongs to the scenario, not the model provider. Pointers let
// authors distinguish omitted defaults from probability zero / views disabled.
type PlayOptions struct {
	FollowUpProbability *float64 `yaml:"follow_up_probability,omitempty" json:",omitempty"`
	Connections         []string `yaml:"connections,omitempty" json:",omitempty"`
	Tones               []string `yaml:"tones,omitempty" json:",omitempty"`
	PrivateViews        *bool    `yaml:"private_views,omitempty" json:",omitempty"`
	PromptFormat        string   `yaml:"prompt_format,omitempty" json:",omitempty"`
	HistoryFormat       string   `yaml:"history_format,omitempty" json:",omitempty"`
}

type TurnDirective struct {
	FollowUp          bool   `json:"follow_up"`
	QuestionDirection string `json:"question_direction,omitempty"`
	Connection        string `json:"connection"`
	Tone              string `json:"tone,omitempty"`
}
type NarrativePlan struct {
	Seed  int64
	Turns []TurnDirective
}

func Options(s Scenario, st State) PlayOptions {
	p := 0.5
	views := true
	o := PlayOptions{FollowUpProbability: &p, PrivateViews: &views, Connections: []string{"core", "core", "other_player", "history", "direct", "direct"}, PromptFormat: "xml", HistoryFormat: "attributed"}
	// Existing saves retain their original prompt contract unless explicitly
	// configured; no new random decisions are introduced during restore.
	if st.Narrative == nil {
		views = true
		o.PromptFormat = "plain"
		o.HistoryFormat = "raw"
	}
	if x := s.Play; x != nil {
		if x.FollowUpProbability != nil {
			p = *x.FollowUpProbability
		}
		if x.PrivateViews != nil {
			views = *x.PrivateViews
		}
		if len(x.Connections) > 0 {
			o.Connections = slices.Clone(x.Connections)
		}
		o.Tones = slices.Clone(x.Tones)
		if x.PromptFormat != "" {
			o.PromptFormat = x.PromptFormat
		}
		if x.HistoryFormat != "" {
			o.HistoryFormat = x.HistoryFormat
		}
	}
	return o
}

func validatePlay(p *PlayOptions) error {
	if p == nil {
		return nil
	}
	if p.FollowUpProbability != nil && (math.IsNaN(*p.FollowUpProbability) || math.IsInf(*p.FollowUpProbability, 0) || *p.FollowUpProbability < 0 || *p.FollowUpProbability > 1) {
		return fmt.Errorf("follow_up_probability must be between 0 and 1")
	}
	if len(p.Connections) > 64 || len(p.Tones) > 64 {
		return fmt.Errorf("at most 64 weighted entries")
	}
	for _, x := range p.Connections {
		if !slices.Contains([]string{"core", "other_player", "history", "direct"}, x) {
			return fmt.Errorf("unknown connection %q", x)
		}
	}
	for _, x := range p.Tones {
		if !slices.Contains([]string{"light", "gray", "shadow"}, x) {
			return fmt.Errorf("unknown tone %q", x)
		}
	}
	if p.PromptFormat != "" && p.PromptFormat != "plain" && p.PromptFormat != "xml" {
		return fmt.Errorf("prompt_format must be plain or xml")
	}
	if p.HistoryFormat != "" && p.HistoryFormat != "raw" && p.HistoryFormat != "attributed" {
		return fmt.Errorf("history_format must be raw or attributed")
	}
	return nil
}

func planNarrative(s Scenario, seed int64, playerCount int) *NarrativePlan {
	o := Options(s, State{Narrative: &NarrativePlan{}})
	plan := &NarrativePlan{Seed: seed}
	count := 0
	for _, stage := range s.Stages {
		count += stage.Turns
	}
	opportunities := rand.New(rand.NewSource(seed ^ 0x464f4c4c4f57))
	connections := rand.New(rand.NewSource(seed ^ 0x434f4e4e454354))
	tones := rand.New(rand.NewSource(seed ^ 0x544f4e4553))
	directions := []string{"motivation", "cost", "contradiction"}
	for i := 0; i < count; i++ {
		d := TurnDirective{FollowUp: opportunities.Float64() < *o.FollowUpProbability, Connection: o.Connections[connections.Intn(len(o.Connections))]}
		if (i == 0 && d.Connection == "history") || (playerCount < 2 && d.Connection == "other_player") {
			d.Connection = "direct"
		}
		if d.FollowUp {
			d.QuestionDirection = directions[opportunities.Intn(len(directions))]
		}
		if len(o.Tones) > 0 {
			if i > 0 && tones.Float64() < 0.6 {
				d.Tone = plan.Turns[i-1].Tone
			} else {
				d.Tone = o.Tones[tones.Intn(len(o.Tones))]
			}
		}
		plan.Turns = append(plan.Turns, d)
	}
	return plan
}

// Directive exposes only this turn's saved decision, never the future plan.
func Directive(s State) *TurnDirective {
	if s.Narrative == nil || s.CompletedTurns >= len(s.Narrative.Turns) || (s.Phase != Answer && s.Phase != FollowUp && s.Phase != Reply) {
		return nil
	}
	d := s.Narrative.Turns[s.CompletedTurns]
	return &d
}

// UnsealedRecordCount is the upper bound for public projections. Records
// within this prefix still include private setup data; callers must project
// names/public utterances, never serialize raw records to a player.
func UnsealedRecordCount(s State) int {
	if s.SealedFinale && s.Phase != Finished {
		for i, r := range s.Records {
			if r.Action == Conclude {
				return i
			}
		}
	}
	return len(s.Records)
}
