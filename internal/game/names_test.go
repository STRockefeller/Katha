package game_test

import (
	"errors"
	"reflect"
	"testing"

	"katha/internal/game"
)

func TestNewGameRequiresNamesAndRejectsRenaming(t *testing.T) {
	s := fixture(t)
	s.Roles[1].Name = " "
	_, err := game.New(s, players(), 1)
	var problem *game.ValidationError
	if !errors.As(err, &problem) || problem.Path != "roles[1].name" {
		t.Fatalf("missing name: %v", err)
	}
	e := newEngine(t, fixture(t), 1)
	before := e.Snapshot()
	c := fakePlayer(e.View())
	c.Character.Name = "擅自改名"
	if _, err := e.Apply(c); err == nil || !reflect.DeepEqual(before, e.Snapshot()) {
		t.Fatal("renaming accepted or mutated state")
	}
}

func TestLegacyNamesSurviveRestoreAndUnfinishedSetup(t *testing.T) {
	for _, count := range []int{0, 1, 3} {
		e := newEngine(t, fixture(t), 1)
		for i := 0; i < count; i++ {
			step(t, e)
		}
		resource, saved := e.Scenario(), e.Snapshot()
		for i := range resource.Roles {
			resource.Roles[i].Name = ""
		}
		for i := range saved.Records {
			r := &saved.Records[i]
			r.Character.Name = "舊姓名-" + r.PlayerID
			for seat, p := range saved.Players {
				if p.ID == r.PlayerID {
					saved.Characters[seat].Name = r.Character.Name
				}
			}
		}
		restored, err := game.Restore(resource, saved)
		if err != nil || !reflect.DeepEqual(saved, restored.Snapshot()) {
			t.Fatalf("legacy setup count %d: %v", count, err)
		}
		for restored.View().Phase == game.Setup {
			c := fakePlayer(restored.View())
			c.Character.Name = "新完成舊局-" + c.PlayerID
			if _, err := restored.Apply(c); err != nil {
				t.Fatal(err)
			}
		}
		if _, err := game.Restore(resource, restored.Snapshot()); err != nil {
			t.Fatal("legacy continuation cannot reload", err)
		}
		if _, err := game.New(resource, players(), 1); err == nil {
			t.Fatal("legacy restore bypass leaked into new games")
		}
	}
}
