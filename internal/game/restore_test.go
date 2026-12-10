package game_test

import (
	"encoding/json"
	"reflect"
	"testing"

	"katha/internal/game"
)

func TestRestoreEveryStep(t *testing.T) {
	for _, mode := range []string{game.FixedTurns, game.EndingCard} {
		t.Run(mode, func(t *testing.T) {
			s := fixture(t)
			if mode == game.EndingCard {
				s.Ending.Mode = mode
				s.Ending.AfterTurns = 0
				s.Ending.AfterQuestionCards = 2
			}
			e := newEngine(t, s, 42)
			for {
				// Exercise the actual JSON representation, not only in-memory structs.
				data, err := json.Marshal(e.Snapshot())
				if err != nil {
					t.Fatal(err)
				}
				var saved game.State
				if err = json.Unmarshal(data, &saved); err != nil {
					t.Fatal(err)
				}
				restored, err := game.Restore(e.Scenario(), saved)
				if err != nil {
					t.Fatalf("phase %s: %v", saved.Phase, err)
				}
				if !reflect.DeepEqual(restored.Snapshot(), e.Snapshot()) || !reflect.DeepEqual(restored.View(), e.View()) {
					t.Fatal("restored game differs")
				}
				if e.View().Phase == game.Finished {
					break
				}
				c := fakePlayer(e.View())
				a, err := e.Apply(c)
				if err != nil {
					t.Fatal(err)
				}
				b, err := restored.Apply(c)
				if err != nil {
					t.Fatal(err)
				}
				if !reflect.DeepEqual(a, b) || !reflect.DeepEqual(e.Snapshot(), restored.Snapshot()) {
					t.Fatal("continuation changed")
				}
			}
		})
	}
}

func TestRestoreRejectsCorruptState(t *testing.T) {
	e := newEngine(t, fixture(t), 42)
	setup(t, e)
	step(t, e)
	for _, tc := range []struct {
		name   string
		change func(*game.State)
	}{
		{"actor", func(s *game.State) { s.Actor = 999 }},
		{"phase", func(s *game.State) { s.Phase = "unknown" }},
		{"revision", func(s *game.State) { s.Revision++ }},
		{"deck missing", func(s *game.State) { s.Deck = nil }},
		{"card unknown", func(s *game.State) { s.Deck[0].CardID = "missing" }},
		{"stage unknown", func(s *game.State) { s.Deck[0].StageID = "missing" }},
		{"repeat card", func(s *game.State) { s.Deck[1] = s.Deck[0] }},
		{"draw cursor", func(s *game.State) { s.NextDraw = -1 }},
		{"extra marker", func(s *game.State) { s.Deck = append(s.Deck, game.Draw{Ending: true}) }},
		{"record metadata", func(s *game.State) { s.Records[0].StageID = "invented" }},
		{"wrong actor record", func(s *game.State) { s.Records[0].PlayerID = "missing" }},
		{"character", func(s *game.State) { s.Characters[0].Name = "changed" }},
		{"follow up count", func(s *game.State) { s.FollowUpCounts[0]++ }},
	} {
		t.Run(tc.name, func(t *testing.T) {
			saved := e.Snapshot()
			tc.change(&saved)
			if _, err := game.Restore(e.Scenario(), saved); err == nil {
				t.Fatal("corrupt state accepted")
			}
		})
	}
}

func TestCloneAndResourceOwnership(t *testing.T) {
	e := newEngine(t, fixture(t), 42)
	copy := e.Clone()
	step(t, copy)
	if e.Snapshot().Revision != 0 {
		t.Fatal("candidate changed original")
	}
	s := e.Scenario()
	s.Roles[0].Prompts[0] = "changed"
	if e.View().Role.Prompts[0] == "changed" {
		t.Fatal("resource alias")
	}
}
