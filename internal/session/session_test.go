package session_test

import (
	"context"
	"encoding/json"
	"errors"
	"reflect"
	"testing"

	"katha/internal/game"
	"katha/internal/llm"
	"katha/internal/player"
	"katha/internal/scenario"
	"katha/internal/session"
)

type memoryStore struct {
	saved session.Checkpoint
	fail  bool
	calls int
}

func TestGenerationMetadataValidationAndOwnership(t *testing.T) {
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
	if err = s.SubmitGenerated(c, llm.Usage{PromptTokens: 10, CompletionTokens: 5, TotalTokens: 15}); err != nil {
		t.Fatal(err)
	}
	for _, mutate := range []func(*session.Checkpoint){
		func(cp *session.Checkpoint) { cp.Generations[0].CommandID = "missing" },
		func(cp *session.Checkpoint) { cp.Generations[0].Usage.TotalTokens = -1 },
		func(cp *session.Checkpoint) { cp.Generations[0].Model = "changed" },
		func(cp *session.Checkpoint) { cp.Generations = append(cp.Generations, cp.Generations[0]) },
		func(cp *session.Checkpoint) { cp.Players[0].Generation.MaxTurns = 1 },
	} {
		bad := s.Checkpoint()
		mutate(&bad)
		if _, err = session.Restore(bad, store); err == nil {
			t.Fatal("bad metadata/config accepted")
		}
	}
	copy := s.Checkpoint()
	copy.Generations[0].Model = "changed"
	if s.Checkpoint().Generations[0].Model == "changed" {
		t.Fatal("generation slice aliases session")
	}
	if _, err = session.Restore(s.Checkpoint(), store); err != nil {
		t.Fatal(err)
	}
}

func (m *memoryStore) Save(cp session.Checkpoint) error {
	m.calls++
	if m.fail {
		return errors.New("disk unavailable")
	}
	data, _ := json.Marshal(cp)
	return json.Unmarshal(data, &m.saved)
}
func start(t *testing.T, store session.Store) *session.Session {
	t.Helper()
	s, err := scenario.LoadFile("../../docs/examples/scenario.yaml")
	if err != nil {
		t.Fatal(err)
	}
	ps := []game.Player{{ID: "a", RoleID: "debtor"}, {ID: "b", RoleID: "navigator"}, {ID: "c", RoleID: "passenger"}}
	cfg := []session.PlayerConfig{{PlayerID: "a", Backend: session.Fake}, {PlayerID: "b", Backend: session.Fake}, {PlayerID: "c", Backend: session.Fake}}
	sess, err := session.New(s, ps, cfg, 42, store)
	if err != nil {
		t.Fatal(err)
	}
	return sess
}
func next(t *testing.T, s *session.Session) game.Command {
	t.Helper()
	c, err := (player.Fake{}).Act(context.Background(), s.View())
	if err != nil {
		t.Fatal(err)
	}
	c.ID = s.CommandID()
	return c
}

func TestSaveFailureRetainsCandidate(t *testing.T) {
	store := &memoryStore{}
	s := start(t, store)
	before := s.Snapshot()
	c := next(t, s)
	store.fail = true
	if err := s.Submit(c); err == nil {
		t.Fatal("expected save failure")
	}
	if !s.HasPending() || !reflect.DeepEqual(before, s.Snapshot()) {
		t.Fatal("failed save advanced committed state")
	}
	if err := s.Submit(c); !errors.Is(err, session.ErrPending) {
		t.Fatal("new command accepted while pending")
	}
	if err := s.RetrySave(); err == nil {
		t.Fatal("retry should fail")
	}
	store.fail = false
	if err := s.RetrySave(); err != nil {
		t.Fatal(err)
	}
	if s.HasPending() || s.Snapshot().Revision != 1 || len(s.Snapshot().Records) != 1 {
		t.Fatal("retry duplicated/lost operation")
	}
	if !reflect.DeepEqual(s.Snapshot(), store.saved.State) {
		t.Fatal("disk differs")
	}
	if err := s.Submit(c); err == nil {
		t.Fatal("replay accepted")
	}
	if store.calls != 4 {
		t.Fatalf("unexpected save calls %d", store.calls)
	}
}

func TestRestartEveryPhase(t *testing.T) {
	store := &memoryStore{}
	s := start(t, store)
	seen := map[game.Phase]bool{}
	for {
		seen[s.View().Phase] = true
		original := s.Snapshot()
		var err error
		s, err = session.Restore(store.saved, store)
		if err != nil {
			t.Fatal(err)
		}
		if !reflect.DeepEqual(original, s.Snapshot()) {
			t.Fatal("restart changed state")
		}
		if s.View().Phase == game.Finished {
			break
		}
		if err = s.Submit(next(t, s)); err != nil {
			t.Fatal(err)
		}
	}
	for _, p := range []game.Phase{game.Setup, game.Answer, game.FollowUp, game.Reply, game.Finale, game.Finished} {
		if !seen[p] {
			t.Errorf("did not test %s", p)
		}
	}
	if s.Backend("a") != session.Fake || s.Backend("missing") != "" {
		t.Fatal("backend mismatch")
	}
}

func TestCheckpointValidationAndOwnership(t *testing.T) {
	store := &memoryStore{}
	s := start(t, store)
	for _, mutate := range []func(*session.Checkpoint){
		func(cp *session.Checkpoint) { cp.FormatVersion++ },
		func(cp *session.Checkpoint) { cp.GameID = "bad" },
		func(cp *session.Checkpoint) { cp.Scenario.Title = "changed" },
		func(cp *session.Checkpoint) { cp.Players[0].Backend = "unknown" },
		func(cp *session.Checkpoint) { cp.Players[0].Backend = session.Manual },
		func(cp *session.Checkpoint) { cp.Players[0].PlayerID = "unknown" },
		func(cp *session.Checkpoint) { cp.Players = nil },
	} {
		cp := s.Checkpoint()
		mutate(&cp)
		if _, err := session.Restore(cp, store); err == nil {
			t.Fatal("bad checkpoint accepted")
		}
	}
	cp := s.Checkpoint()
	cp.Scenario.Title = "changed"
	cp.Players[0].Backend = "bad"
	if s.Scenario().Title == "changed" || s.Backend("a") == "bad" {
		t.Fatal("checkpoint aliases session")
	}
	if _, err := session.Restore(s.Checkpoint(), nil); err == nil {
		t.Fatal("nil store accepted")
	}
	if err := s.RetrySave(); err != nil {
		t.Fatal(err)
	}
}
