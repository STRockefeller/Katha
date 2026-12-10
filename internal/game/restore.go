package game

import (
	"fmt"
	"reflect"
)

// Scenario returns an independent copy of this game's resource snapshot.
func (e *Engine) Scenario() Scenario { return cloneScenario(e.scenario) }

// Clone provides an isolated candidate for a save-before-commit transaction.
func (e *Engine) Clone() *Engine {
	return &Engine{scenario: cloneScenario(e.scenario), state: cloneState(e.state)}
}

// Restore validates the saved actual deck and replays accepted operations to
// verify all derived state. It never regenerates answers or reshuffles cards.
func Restore(resource Scenario, saved State) (*Engine, error) {
	e, err := New(resource, saved.Players, 0)
	if err != nil {
		return nil, fmt.Errorf("restore players/scenario: %w", err)
	}
	if err := validateDeck(resource, saved.Deck); err != nil {
		return nil, err
	}
	e.state.Deck = append([]Draw(nil), saved.Deck...)
	for i, record := range saved.Records {
		_, err := e.Apply(Command{ID: record.CommandID, Revision: uint64(i), PlayerID: record.PlayerID,
			Action: record.Action, Text: record.Text, Character: record.Character})
		if err != nil {
			return nil, fmt.Errorf("restore records[%d]: %w", i, err)
		}
	}
	if !reflect.DeepEqual(e.state, saved) {
		return nil, fmt.Errorf("saved state does not match accepted operations")
	}
	return e, nil
}

func validateDeck(s Scenario, deck []Draw) error {
	plain := make([]Draw, 0, len(deck))
	marker := -1
	for _, d := range deck {
		if d.Ending {
			if marker >= 0 || d.CardID != "" || d.StageID != "" {
				return fmt.Errorf("invalid ending marker")
			}
			marker = len(plain)
		} else {
			plain = append(plain, d)
		}
	}
	if s.Ending.Mode == FixedTurns && marker >= 0 {
		return fmt.Errorf("unexpected ending marker")
	}
	if s.Ending.Mode == EndingCard && (marker < s.Ending.AfterQuestionCards || marker > len(plain)) {
		return fmt.Errorf("missing or misplaced ending marker")
	}
	pos := 0
	for _, stage := range s.Stages {
		allowed := map[string]bool{}
		for _, id := range stage.Deck {
			allowed[id] = true
		}
		used := map[string]bool{}
		for i := 0; i < stage.Turns; i++ {
			if pos >= len(plain) {
				return fmt.Errorf("saved deck is too short")
			}
			d := plain[pos]
			pos++
			if d.StageID != stage.ID || !allowed[d.CardID] || used[d.CardID] {
				return fmt.Errorf("invalid saved draw at index %d", pos-1)
			}
			if stage.Draw == Ordered && d.CardID != stage.Deck[i] {
				return fmt.Errorf("ordered deck was changed")
			}
			used[d.CardID] = true
		}
	}
	if pos != len(plain) {
		return fmt.Errorf("saved deck is too long")
	}
	return nil
}
