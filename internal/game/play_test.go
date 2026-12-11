package game_test

import (
	"reflect"
	"testing"

	"katha/internal/game"
)

func TestNarrativePlanIsDurableAndDoesNotReroll(t *testing.T) {
	s := fixture(t)
	p := 0.5
	s.Play = &game.PlayOptions{FollowUpProbability: &p, Connections: []string{"history", "other_player", "direct"}, Tones: []string{"light", "gray", "shadow"}}
	e := newEngine(t, s, 812)
	original := e.Snapshot()
	copy := e.Snapshot()
	copy.Narrative.Turns[0].Connection = "mutated"
	if !reflect.DeepEqual(original, e.Snapshot()) {
		t.Fatal("plan aliases snapshot")
	}
	if original.Narrative.Turns[0].Connection == "history" {
		t.Fatal("first turn has no public history")
	}
	for e.View().Phase != game.Finished {
		before := e.Snapshot()
		restored, err := game.Restore(e.Scenario(), before)
		if err != nil {
			t.Fatal(err)
		}
		if !reflect.DeepEqual(e.View(), restored.View()) || !reflect.DeepEqual(original.Narrative, restored.Snapshot().Narrative) {
			t.Fatal("restore rerolled directions")
		}
		bad := fakePlayer(e.View())
		bad.Revision++
		if _, err = e.Apply(bad); err == nil {
			t.Fatal("bad revision accepted")
		}
		if !reflect.DeepEqual(before, e.Snapshot()) {
			t.Fatal("failed operation rerolled")
		}
		if _, err = e.Apply(fakePlayer(e.View())); err != nil {
			t.Fatal(err)
		}
	}
	corrupt := original
	corrupt.Narrative.Turns[0].Tone = "shadow-invalid"
	if _, err := game.Restore(s, corrupt); err == nil {
		t.Fatal("changed plan accepted")
	}
}

func TestFollowUpProbabilityEndpointsAndLegacy(t *testing.T) {
	for _, prob := range []float64{0, 1} {
		s := fixture(t)
		s.Play = &game.PlayOptions{FollowUpProbability: &prob}
		e := newEngine(t, s, 99)
		for e.View().Phase != game.Finished {
			v := e.View()
			if _, err := e.Apply(fakePlayer(v)); err != nil {
				t.Fatal(err)
			}
			if v.Phase == game.Answer && (e.View().Phase == game.FollowUp) != (prob == 1) {
				t.Fatal("wrong opportunity", prob)
			}
		}
	}
	s := fixture(t)
	e := newEngine(t, s, 1)
	saved := e.Snapshot()
	saved.Narrative = nil
	saved.SealedFinale = false
	old, err := game.Restore(s, saved)
	if err != nil {
		t.Fatal(err)
	}
	if old.Snapshot().Narrative != nil || old.Snapshot().SealedFinale {
		t.Fatal("legacy save changed rules")
	}
}

func TestSealedEndingsCannotBecomePublicEvidence(t *testing.T) {
	s := fixture(t)
	p := 0.0
	s.Play = &game.PlayOptions{FollowUpProbability: &p}
	e := newEngine(t, s, 11)
	for e.View().Phase != game.Finale {
		if _, err := e.Apply(fakePlayer(e.View())); err != nil {
			t.Fatal(err)
		}
	}
	c := fakePlayer(e.View())
	c.Text = "我拿著SEALED_OBJECT離開。"
	c.PublicEntities = []game.EntityMention{{Name: "SEALED_OBJECT", Kind: "object", PlayerID: c.PlayerID, Relation: "拿著", Evidence: c.Text, SourceRevision: c.Revision}}
	if _, err := e.Apply(c); err != nil {
		t.Fatal(err)
	}
	for _, entry := range game.PublicKnowledge(s, e.Snapshot()) {
		if entry.Name == "SEALED_OBJECT" {
			t.Fatal("sealed ledger leaked")
		}
	}
	next := fakePlayer(e.View())
	next.PublicEntities = c.PublicEntities
	if _, err := e.Apply(next); err == nil {
		t.Fatal("sealed quote was usable as evidence")
	}
	for e.View().Phase != game.Finished {
		if _, err := e.Apply(fakePlayer(e.View())); err != nil {
			t.Fatal(err)
		}
	}
	found := false
	for _, entry := range game.PublicKnowledge(s, e.Snapshot()) {
		found = found || entry.Name == "SEALED_OBJECT"
	}
	if !found {
		t.Fatal("ending never revealed")
	}
}
