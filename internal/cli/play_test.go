package cli

import (
	"bytes"
	"context"
	"errors"
	"io"
	"strings"
	"testing"

	"katha/internal/game"
	"katha/internal/scenario"
	"katha/internal/session"
)

type failingStore struct {
	calls             int
	remainingFailures int
	saved             session.Checkpoint
}

func (f *failingStore) Save(cp session.Checkpoint) error {
	f.calls++
	if f.calls > 1 && f.remainingFailures > 0 {
		f.remainingFailures--
		return errors.New("injected write failure")
	}
	f.saved = cp
	return nil
}
func pendingSession(t *testing.T, store session.Store) *session.Session {
	t.Helper()
	s, err := scenario.LoadFile("../../docs/examples/scenario.yaml")
	if err != nil {
		t.Fatal(err)
	}
	ps := []game.Player{{ID: "a", RoleID: "debtor"}, {ID: "b", RoleID: "navigator"}, {ID: "c", RoleID: "passenger"}}
	configs := []session.PlayerConfig{{PlayerID: "a", Backend: session.Fake}, {PlayerID: "b", Backend: session.Fake}, {PlayerID: "c", Backend: session.Fake}}
	ss, err := session.New(s, ps, configs, 1, store)
	if err != nil {
		t.Fatal(err)
	}
	return ss
}
func TestPlayRetriesSameCandidate(t *testing.T) {
	store := &failingStore{remainingFailures: 2}
	s := pendingSession(t, store)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	var out bytes.Buffer
	term := newTerminal(ctx, strings.NewReader("invalid\nretry\nretry\n"), &out)
	if err := play(ctx, s, term, "test.json"); err != nil {
		t.Fatal(err)
	}
	if s.View().Phase != game.Finished {
		t.Fatal("did not complete")
	}
	if store.calls != len(s.Snapshot().Records)+3 {
		t.Fatal("unexpected save count")
	}
	if strings.Count(out.String(), "[建立角色] a\n") != 1 {
		t.Fatal("player regenerated after save failure")
	}
	if strings.Count(out.String(), "已存檔 #1｜") != 1 {
		t.Fatal("operation reported twice")
	}
}
func TestPendingQuitPreservesPreviousSave(t *testing.T) {
	store := &failingStore{remainingFailures: 1}
	s := pendingSession(t, store)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	var out bytes.Buffer
	if err := play(ctx, s, newTerminal(ctx, strings.NewReader("/quit\n"), &out), "test.json"); err == nil {
		t.Fatal("unsaved candidate was not reported")
	}
	if store.saved.State.Revision != 0 || s.Snapshot().Revision != 0 || !s.HasPending() {
		t.Fatal("pending quit advanced state")
	}
}
func TestBlockedInputCanBeCanceled(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	r, w := io.Pipe()
	defer r.Close()
	defer w.Close()
	term := newTerminal(ctx, r, io.Discard)
	done := make(chan error, 1)
	go func() { _, err := term.read(ctx, "prompt"); done <- err }()
	cancel()
	if err := <-done; !errors.Is(err, context.Canceled) {
		t.Fatal("input did not honor cancellation", err)
	}
}
