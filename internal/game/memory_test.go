package game_test

import (
	"reflect"
	"testing"

	"katha/internal/game"
)

func TestMemoryProvenanceRestoreAndIsolation(t *testing.T) {
	e := newEngine(t, fixture(t), 19)
	for e.View().Phase == game.Setup {
		c := fakePlayer(e.View())
		c.Character.Goal = "PRIVATE_GOAL_" + c.PlayerID
		c.Character.Boundary = "PRIVATE_BOUNDARY_" + c.PlayerID
		if _, err := e.Apply(c); err != nil {
			t.Fatal(err)
		}
	}
	c := fakePlayer(e.View())
	c.Text = "這是我的星盤，我要把它帶回去。"
	mention := game.EntityMention{Name: "星盤", Kind: "object", PlayerID: c.PlayerID, Relation: "我的", Evidence: c.Text, SourceRevision: c.Revision}
	c.PublicEntities = []game.EntityMention{mention}
	for name, mutate := range map[string]func(*game.Command){
		"private source":    func(c *game.Command) { c.PublicEntities[0].SourceRevision = 0 },
		"invented evidence": func(c *game.Command) { c.PublicEntities[0].Evidence = "別人偷偷藏起的星盤" },
		"private relation":  func(c *game.Command) { c.PublicEntities[0].Relation = "PRIVATE_RELATION" },
		"future source":     func(c *game.Command) { c.PublicEntities[0].SourceRevision++ },
		"unsupported association": func(c *game.Command) {
			for _, p := range e.Snapshot().Players {
				if p.ID != c.PlayerID {
					c.PublicEntities[0].PlayerID = p.ID
					break
				}
			}
		},
		"unknown player": func(c *game.Command) { c.PublicEntities[0].PlayerID = "intruder" },
	} {
		t.Run(name, func(t *testing.T) {
			bad := c
			bad.PublicEntities = append([]game.EntityMention(nil), c.PublicEntities...)
			mutate(&bad)
			if _, err := e.Apply(bad); err == nil {
				t.Fatal("accepted invalid annotation")
			}
		})
	}
	if _, err := e.Apply(c); err != nil {
		t.Fatal(err)
	}
	before := e.Snapshot()
	c.PublicEntities[0].Name = "MUTATED"
	snapshot := e.Snapshot()
	snapshot.Records[len(snapshot.Records)-1].PublicEntities[0].Name = "MUTATED"
	if !reflect.DeepEqual(before, e.Snapshot()) {
		t.Fatal("annotation alias")
	}
	ledger := game.PublicKnowledge(e.Scenario(), before)
	entry := ledger[len(ledger)-1]
	if entry.Name != "星盤" || entry.PlayerID != c.PlayerID || entry.SpeakerID != c.PlayerID || entry.CommandID != c.ID {
		t.Fatal("lost attribution", entry)
	}
	restored, err := game.Restore(e.Scenario(), before)
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(game.PublicKnowledge(restored.Scenario(), restored.Snapshot()), ledger) {
		t.Fatal("ledger changed on restore")
	}
	// A later conflicting claim must not silently take over the earlier entity.
	for e.View().Phase != game.Answer {
		next := fakePlayer(e.View())
		if _, err = e.Apply(next); err != nil {
			t.Fatal(err)
		}
	}
	next := fakePlayer(e.View())
	next.Text = "星盤是我的。"
	next.PublicEntities = []game.EntityMention{{Name: "星盤", Kind: "object", PlayerID: next.PlayerID, Relation: "我的", Evidence: next.Text, SourceRevision: next.Revision}}
	if next.PlayerID == c.PlayerID {
		t.Fatal("expected another speaker")
	}
	if _, err = e.Apply(next); err != nil {
		t.Fatal(err)
	}
	conflicts := 0
	for _, entry := range game.PublicKnowledge(e.Scenario(), e.Snapshot()) {
		if entry.Name == "星盤" && entry.MultiplePlayers {
			conflicts++
		}
	}
	if conflicts != 2 {
		t.Fatal("conflicting owners were overwritten")
	}
}

func TestQuestionsCannotEstablishOwnership(t *testing.T) {
	e := newEngine(t, fixture(t), 1)
	for e.View().Phase != game.FollowUp {
		if _, err := e.Apply(fakePlayer(e.View())); err != nil {
			t.Fatal(err)
		}
	}
	c := fakePlayer(e.View())
	c.Action = game.Ask
	c.Text = "星盤是我的嗎？"
	c.PublicEntities = []game.EntityMention{{Name: "星盤", Kind: "object", PlayerID: c.PlayerID, Relation: "我的", Evidence: c.Text, SourceRevision: c.Revision}}
	if _, err := e.Apply(c); err == nil {
		t.Fatal("question established ownership")
	}
	mention := c.PublicEntities[0]
	c.PublicEntities = nil
	if _, err := e.Apply(c); err != nil {
		t.Fatal(err)
	}
	reply := fakePlayer(e.View())
	reply.PublicEntities = []game.EntityMention{mention}
	if err := game.ValidateMemory(reply, e.Snapshot()); err == nil || game.MemoryErrorCode(err) != "question_source" {
		t.Fatal("past question missing its diagnostic reason", err)
	}
}
