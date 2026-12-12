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
	seed := int64(0)
	if saved.Narrative != nil {
		seed = saved.Narrative.Seed
	}
	e, err := newEngine(resource, saved.Players, seed, false)
	if err != nil {
		return nil, fmt.Errorf("restore players/scenario: %w", err)
	}
	e.state.SealedFinale = saved.SealedFinale
	if saved.Narrative == nil {
		e.state.Narrative = nil
	}
	if err := validateDeck(resource, saved.Deck); err != nil {
		return nil, err
	}
	if saved.RulesVersion == 0 {
		if saved.TurnOrder != nil {
			return nil, fmt.Errorf("legacy save must not contain turn order")
		}
		e.state.RulesVersion = 0
		e.state.TurnOrder = nil
		e.state.Actor = 0
		e.state.Answerer = 0
	} else if saved.RulesVersion == 1 {
		if len(saved.TurnOrder) != len(saved.Players) {
			return nil, fmt.Errorf("invalid turn order length")
		}
		seen := map[int]bool{}
		for _, seat := range saved.TurnOrder {
			if seat < 0 || seat >= len(saved.Players) || seen[seat] {
				return nil, fmt.Errorf("invalid turn order")
			}
			seen[seat] = true
		}
		e.state.TurnOrder = append([]int(nil), saved.TurnOrder...)
		e.state.Actor = saved.TurnOrder[0]
		e.state.Answerer = saved.TurnOrder[0]
	} else {
		return nil, fmt.Errorf("unsupported rules version %d", saved.RulesVersion)
	}
	e.state.Deck = append([]Draw(nil), saved.Deck...)
	for i, record := range saved.Records {
		_, err := e.Apply(Command{ID: record.CommandID, Revision: uint64(i), PlayerID: record.PlayerID,
			Action: record.Action, Text: record.Text, Character: record.Character, PublicEntities: record.PublicEntities})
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
