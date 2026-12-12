// Package game implements the narrative game's rules without I/O or model APIs.
package game

import (
	"fmt"
	"strings"
)

type Scenario struct {
	Play          *PlayOptions `yaml:"play,omitempty" json:",omitempty"`
	SchemaVersion int          `yaml:"schema_version"`
	ID            string       `yaml:"id"`
	Version       string       `yaml:"version"`
	Title         string       `yaml:"title"`
	Premise       string       `yaml:"premise"`
	Focus         string       `yaml:"focus,omitempty" json:",omitempty"`
	Players       PlayerLimits `yaml:"players"`
	Roles         []Role       `yaml:"roles"`
	Cards         []Card       `yaml:"cards"`
	Stages        []Stage      `yaml:"stages"`
	Ending        Ending       `yaml:"ending"`
}
type PlayerLimits struct {
	Min int `yaml:"min"`
	Max int `yaml:"max"`
}
type Role struct {
	Name           string       `yaml:"name" json:",omitempty"`
	PublicEntities []RoleEntity `yaml:"public_entities,omitempty" json:",omitempty"`
	// PublicFacts contains observable facts shared with all players. Background remains private for legacy saves.
	PublicFacts string   `yaml:"public_facts,omitempty" json:",omitempty"`
	ID          string   `yaml:"id"`
	Title       string   `yaml:"title"`
	Prompts     []string `yaml:"prompts"`
	Background  string   `yaml:"background,omitempty" json:",omitempty"`
}
type Card struct {
	ID   string   `yaml:"id"`
	Text string   `yaml:"text"`
	Tags []string `yaml:"tags"`
}
type Stage struct {
	ID    string   `yaml:"id"`
	Deck  []string `yaml:"deck"`
	Draw  string   `yaml:"draw"`
	Turns int      `yaml:"turns"`
}
type Ending struct {
	Mode               string `yaml:"mode"`
	AfterTurns         int    `yaml:"after_turns,omitempty"`
	AfterQuestionCards int    `yaml:"after_question_cards,omitempty"`
	FinalQuestion      string `yaml:"final_question"`
}

const (
	Ordered    = "ordered"
	Shuffled   = "shuffle_without_replacement"
	FixedTurns = "fixed_turns"
	EndingCard = "ending_card"
)

// ValidationError identifies a field path, including when data came from Go.
type ValidationError struct{ Path, Message string }

func (e *ValidationError) Error() string { return e.Path + ": " + e.Message }
func invalid(path, message string) error { return &ValidationError{path, message} }
func required(path, value string) error {
	if strings.TrimSpace(value) == "" {
		return invalid(path, "must not be blank")
	}
	return nil
}

func (s Scenario) Validate() error { return s.validate(true) }

// Only saved snapshots may omit names; new games always require them.
func (s Scenario) validate(requireNames bool) error {
	if err := validatePlay(s.Play); err != nil {
		return invalid("play", err.Error())
	}
	if s.SchemaVersion != 1 {
		return invalid("schema_version", "must be 1")
	}
	for _, f := range []struct{ p, v string }{{"id", s.ID}, {"version", s.Version}, {"title", s.Title}, {"premise", s.Premise}, {"ending.final_question", s.Ending.FinalQuestion}} {
		if err := required(f.p, f.v); err != nil {
			return err
		}
	}
	if s.Players.Min < 2 || s.Players.Max < s.Players.Min {
		return invalid("players", "require 2 <= min <= max")
	}
	if len(s.Roles) < s.Players.Max {
		return invalid("roles", "must provide at least players.max distinct roles")
	}
	roles := map[string]bool{}
	for i, r := range s.Roles {
		p := fmt.Sprintf("roles[%d]", i)
		if err := required(p+".id", r.ID); err != nil {
			return err
		}
		if roles[r.ID] {
			return invalid(p+".id", "duplicate role ID")
		}
		roles[r.ID] = true
		if requireNames || r.Name != "" {
			if err := required(p+".name", r.Name); err != nil {
				return err
			}
		}
		if err := required(p+".title", r.Title); err != nil {
			return err
		}
		if err := validateRoleEntities(r); err != nil {
			return invalid(p+".public_entities", err.Error())
		}
		if len(r.Prompts) == 0 {
			return invalid(p+".prompts", "at least one prompt is required")
		}
		for j, v := range r.Prompts {
			if err := required(fmt.Sprintf("%s.prompts[%d]", p, j), v); err != nil {
				return err
			}
		}
	}
	cards := map[string]bool{}
	for i, c := range s.Cards {
		p := fmt.Sprintf("cards[%d]", i)
		if err := required(p+".id", c.ID); err != nil {
			return err
		}
		if cards[c.ID] {
			return invalid(p+".id", "duplicate card ID")
		}
		cards[c.ID] = true
		if err := required(p+".text", c.Text); err != nil {
			return err
		}
	}
	if len(s.Stages) == 0 {
		return invalid("stages", "at least one stage is required")
	}
	stages, used := map[string]bool{}, map[string]bool{}
	total := 0
	for i, st := range s.Stages {
		p := fmt.Sprintf("stages[%d]", i)
		if err := required(p+".id", st.ID); err != nil {
			return err
		}
		if stages[st.ID] {
			return invalid(p+".id", "duplicate stage ID")
		}
		stages[st.ID] = true
		if st.Draw != Ordered && st.Draw != Shuffled {
			return invalid(p+".draw", "must be ordered or shuffle_without_replacement")
		}
		if st.Turns <= 0 || st.Turns > len(st.Deck) {
			return invalid(p+".turns", "must be positive and no greater than deck size")
		}
		// Bound sums by actual slices, avoiding overflow from untrusted integer fields.
		for j, id := range st.Deck {
			path := fmt.Sprintf("%s.deck[%d]", p, j)
			if !cards[id] {
				return invalid(path, "unknown card ID")
			}
			if used[id] {
				return invalid(path, "card already referenced by a stage")
			}
			used[id] = true
		}
		total += st.Turns
	}
	switch s.Ending.Mode {
	case FixedTurns:
		if s.Ending.AfterTurns <= 0 || s.Ending.AfterTurns > total {
			return invalid("ending.after_turns", "must be positive and reachable within stage turns")
		}
		if s.Ending.AfterQuestionCards != 0 {
			return invalid("ending.after_question_cards", "only valid for ending_card")
		}
	case EndingCard:
		if s.Ending.AfterQuestionCards < 0 || s.Ending.AfterQuestionCards >= total {
			return invalid("ending.after_question_cards", "must be nonnegative and less than total stage turns")
		}
		if s.Ending.AfterTurns != 0 {
			return invalid("ending.after_turns", "only valid for fixed_turns")
		}
	default:
		return invalid("ending.mode", "must be fixed_turns or ending_card")
	}
	return nil
}
