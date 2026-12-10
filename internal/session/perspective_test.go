package session_test

import (
	"strings"
	"testing"

	"katha/internal/llm"
	"katha/internal/session"
)

func TestPrivatePerspectiveSavedWithOperationAndRestored(t *testing.T) {
	store := &memoryStore{}
	base := start(t, store)
	cp := base.Checkpoint()
	for i := range cp.Players {
		cp.Players[i].Backend = session.DeepSeek
		cp.Players[i].Generation = llm.DefaultConfig()
	}
	s, err := session.Restore(cp, store)
	if err != nil {
		t.Fatal(err)
	}
	c := next(t, s)
	p := llm.Perspective{PlayerID: c.PlayerID, ThroughRevision: c.Revision, Core: "PRIVATE_CORE"}
	for _, seat := range s.Snapshot().Players {
		if seat.ID != p.PlayerID {
			p.Players = append(p.Players, llm.Opinion{PlayerID: seat.ID, Opinion: "PRIVATE_OPINION"})
		}
	}
	store.fail = true
	if err = s.SubmitGeneratedWithPerspective(c, llm.Usage{}, p); err == nil {
		t.Fatal("expected save failure")
	}
	if len(s.Checkpoint().Perspectives) != 0 {
		t.Fatal("private views committed before save")
	}
	p.Core = "mutated"
	p.Players[0].Opinion = "mutated"
	store.fail = false
	if err = s.RetrySave(); err != nil {
		t.Fatal(err)
	}
	if len(s.Checkpoint().Perspectives) != 1 || s.Perspective(c.PlayerID).Core != "PRIVATE_CORE" || s.Perspective(c.PlayerID).Players[0].Opinion != "PRIVATE_OPINION" {
		t.Fatal("private view lost, duplicated or aliased")
	}
	restored, err := session.Restore(s.Checkpoint(), store)
	if err != nil {
		t.Fatal(err)
	}
	if restored.Perspective(c.PlayerID).Core != "PRIVATE_CORE" {
		t.Fatal("private memory not restored")
	}
	copy := s.Perspective(c.PlayerID)
	copy.Players[0].Opinion = "changed"
	if s.Perspective(c.PlayerID).Players[0].Opinion == "changed" {
		t.Fatal("private memory alias")
	}
	if strings.Contains(session.Story(s.Checkpoint()), "PRIVATE_") {
		t.Fatal("private perspective exported")
	}
	bad := s.Checkpoint()
	bad.Perspectives[0].ThroughRevision = bad.State.Revision
	if _, err = session.Restore(bad, store); err == nil {
		t.Fatal("future private view accepted")
	}
}
