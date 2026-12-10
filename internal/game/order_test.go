package game_test

import (
	"reflect"
	"slices"
	"testing"

	"katha/internal/game"
)

func TestRandomAssignmentOrderAndNextSeat(t *testing.T) {
	s := fixture(t)
	players := []game.Player{{ID: "a", Human: true}, {ID: "b"}, {ID: "c"}}
	orders, roles, firsts := map[string]bool{}, map[string]bool{}, map[int]bool{}
	for seed := int64(0); seed < 30; seed++ {
		e, err := game.New(s, players, seed)
		if err != nil {
			t.Fatal(err)
		}
		again, err := game.New(s, players, seed)
		if err != nil {
			t.Fatal(err)
		}
		if !reflect.DeepEqual(e.Snapshot(), again.Snapshot()) {
			t.Fatal("seed not reproducible")
		}
		state := e.Snapshot()
		orders[state.Players[state.TurnOrder[0]].ID+state.Players[state.TurnOrder[1]].ID] = true
		roles[state.Players[0].RoleID] = true
		firsts[state.Answerer] = true
		setup(t, e)
		for e.View().Phase != game.Finished {
			before := e.Snapshot()
			if before.Phase == game.FollowUp {
				pos := slices.Index(before.TurnOrder, before.Answerer)
				want := before.TurnOrder[(pos+1)%len(before.TurnOrder)]
				if before.Actor != want {
					t.Fatal("follow-up not assigned to next seat")
				}
				if !slices.Equal(e.View().Allowed, []game.Action{game.Ask, game.Pass}) {
					t.Fatal("new game allows more than ask/pass")
				}
			}
			step(t, e)
		}
	}
	if len(orders) < 2 || len(roles) < 2 || len(firsts) != 3 {
		t.Fatal("order/roles/first seat did not vary")
	}
}
func TestLegacyRulesStillRestore(t *testing.T) {
	e := newEngine(t, fixture(t), 1)
	legacy := e.Snapshot()
	legacy.RulesVersion = 0
	legacy.TurnOrder = nil
	legacy.Actor = 0
	legacy.Answerer = 0
	old, err := game.Restore(e.Scenario(), legacy)
	if err != nil {
		t.Fatal(err)
	}
	setup(t, old)
	step(t, old)
	if !slices.Contains(old.View().Allowed, game.Supplement) {
		t.Fatal("legacy rules changed")
	}
	if _, err = game.Restore(old.Scenario(), old.Snapshot()); err != nil {
		t.Fatal(err)
	}
}
