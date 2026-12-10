package storage_test

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"katha/internal/game"
	"katha/internal/player"
	"katha/internal/scenario"
	"katha/internal/session"
	"katha/internal/storage"
)

func start(t *testing.T, store session.Store) *session.Session {
	t.Helper()
	s, err := scenario.LoadFile("../../docs/examples/scenario.yaml")
	if err != nil {
		t.Fatal(err)
	}
	ps := []game.Player{{ID: "a", RoleID: "debtor"}, {ID: "b", RoleID: "navigator"}, {ID: "c", RoleID: "passenger"}}
	cfg := []session.PlayerConfig{{PlayerID: "a", Backend: session.Fake}, {PlayerID: "b", Backend: session.Fake}, {PlayerID: "c", Backend: session.Fake}}
	ss, err := session.New(s, ps, cfg, 73, store)
	if err != nil {
		t.Fatal(err)
	}
	return ss
}
func command(t *testing.T, s *session.Session) game.Command {
	t.Helper()
	c, err := (player.Fake{}).Act(context.Background(), s.View())
	if err != nil {
		t.Fatal(err)
	}
	c.ID = s.CommandID()
	return c
}

func TestFileRoundTripLockAndConflict(t *testing.T) {
	file := storage.File{Path: filepath.Join(t.TempDir(), "nested", "game.json")}
	s := start(t, file)
	before, err := os.ReadFile(file.Path)
	if err != nil {
		t.Fatal(err)
	}
	if err = os.WriteFile(file.Path+".lock", []byte("held by test"), 0600); err != nil {
		t.Fatal(err)
	}
	if err = s.Submit(command(t, s)); !errors.Is(err, storage.ErrLocked) {
		t.Fatal("expected lock error", err)
	}
	after, _ := os.ReadFile(file.Path)
	if string(after) != string(before) {
		t.Fatal("failed save damaged previous file")
	}
	if err = os.Remove(file.Path + ".lock"); err != nil {
		t.Fatal(err)
	}
	if err = s.RetrySave(); err != nil {
		t.Fatal(err)
	}
	cp, err := file.Load()
	if err != nil {
		t.Fatal(err)
	}
	restored, err := session.Restore(cp, file)
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(restored.Snapshot(), s.Snapshot()) {
		t.Fatal("round trip differs")
	}
	if err = file.Save(cp); err != nil {
		t.Fatal("idempotent save failed", err)
	}
	stale := s.Checkpoint()
	if err = s.Submit(command(t, s)); err != nil {
		t.Fatal(err)
	}
	if err = file.Save(stale); !errors.Is(err, storage.ErrConflict) {
		t.Fatal("stale writer accepted", err)
	}
	other := s.Checkpoint()
	other.GameID = strings.Repeat("f", 32)
	other.State.Revision++
	if err = file.Save(other); !errors.Is(err, storage.ErrConflict) {
		t.Fatal("another game overwrote save", err)
	}
	entries, err := os.ReadDir(filepath.Dir(file.Path))
	if err != nil {
		t.Fatal(err)
	}
	for _, entry := range entries {
		if entry.Name() != "game.json" {
			t.Errorf("unexpected leftover %s", entry.Name())
		}
	}
}

type uncertain struct {
	file           storage.File
	failAfterWrite bool
}

func (u *uncertain) Save(cp session.Checkpoint) error {
	if err := u.file.Save(cp); err != nil {
		return err
	}
	if u.failAfterWrite {
		u.failAfterWrite = false
		return errors.New("completion not observed")
	}
	return nil
}
func TestRetryAfterWriteActuallySucceeded(t *testing.T) {
	u := &uncertain{file: storage.File{Path: filepath.Join(t.TempDir(), "game.json")}}
	s := start(t, u)
	u.failAfterWrite = true
	if err := s.Submit(command(t, s)); err == nil {
		t.Fatal("expected uncertain failure")
	}
	if s.Snapshot().Revision != 0 {
		t.Fatal("committed before success observed")
	}
	if err := s.RetrySave(); err != nil {
		t.Fatal(err)
	}
	if s.Snapshot().Revision != 1 || len(s.Snapshot().Records) != 1 {
		t.Fatal("retry duplicated operation")
	}
}

func TestDecodeAndExportProtection(t *testing.T) {
	dir := t.TempDir()
	file := storage.File{Path: filepath.Join(dir, "game.json")}
	s := start(t, file)
	story := session.Story(s.Checkpoint())
	path := filepath.Join(dir, "story.md")
	if err := storage.Export(path, story); err != nil {
		t.Fatal(err)
	}
	if err := storage.Export(path, story); err != nil {
		t.Fatal("repeat export failed", err)
	}
	if err := storage.Export(path, "different"); !errors.Is(err, storage.ErrConflict) {
		t.Fatal("overwrote export", err)
	}
	for _, data := range []string{"{", `{"unknown":1}`, `{} {}`, `{"format_version":1} trailing`} {
		if err := os.WriteFile(file.Path, []byte(data), 0600); err != nil {
			t.Fatal(err)
		}
		if _, err := file.Load(); err == nil {
			t.Fatalf("invalid JSON accepted: %s", data)
		}
	}
	missing := storage.File{Path: filepath.Join(dir, "missing.json")}
	cp := s.Checkpoint()
	cp.State.Revision = 1
	if err := missing.Save(cp); err == nil {
		t.Fatal("noninitial missing save accepted")
	}
}
