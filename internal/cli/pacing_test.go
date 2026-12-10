package cli

import (
	"bytes"
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"katha/internal/game"
	"katha/internal/storage"
)

func TestDefaultPacingStopsAfterOneLLMParagraph(t *testing.T) {
	factory, calls := mockDeepSeek(t, false)
	save := filepath.Join(t.TempDir(), "game.json")
	var out bytes.Buffer
	// Continue past the introduction, then quit after the first saved paragraph.
	if err := run(context.Background(), []string{"new", "-scenario", fixtureResource(t), "-backend", "deepseek", "-human-seat", "0", "-seed", "42", "-save", save}, strings.NewReader("\n/quit\n"), &out, factory); err != nil {
		t.Fatal(err)
	}
	cp, err := (storage.File{Path: save}).Load()
	if err != nil {
		t.Fatal(err)
	}
	if calls.Load() != 1 || cp.State.Revision != 1 || len(cp.Perspectives) != 1 {
		t.Fatal("AI advanced past the pause")
	}
	if strings.Contains(out.String(), "[假玩家] ") || strings.Contains(out.String(), cp.Perspectives[0].Core) {
		t.Fatal("private initial answers/views printed")
	}
	// A restart paused at the introduction must not issue even one API call.
	if err = run(context.Background(), []string{"resume", "-save", save}, strings.NewReader("/quit\n"), &out, factory); err != nil {
		t.Fatal(err)
	}
	if calls.Load() != 1 {
		t.Fatal("resume called API before Enter")
	}
}
func TestPublicExportOmitsPrivateSetup(t *testing.T) {
	factory, _ := mockDeepSeek(t, false)
	dir := t.TempDir()
	save := filepath.Join(dir, "game.json")
	var out bytes.Buffer
	if err := runFastInternal(context.Background(), []string{"new", "-scenario", fixtureResource(t), "-backend", "deepseek", "-human-seat", "0", "-save", save}, strings.NewReader(""), &out, factory); err != nil {
		t.Fatal(err)
	}
	cp, err := (storage.File{Path: save}).Load()
	if err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(save + ".story.md")
	if err != nil {
		t.Fatal(err)
	}
	for _, record := range cp.State.Records {
		if record.Action != game.CreateCharacter {
			continue
		}
		for _, secret := range []string{record.Character.Goal, record.Character.Boundary} {
			if secret != "" && bytes.Contains(data, []byte(secret)) {
				t.Fatal("private goal/boundary leaked to public export")
			}
		}
		for _, answer := range record.Character.Answers {
			if bytes.Contains(data, []byte(answer)) {
				t.Fatal("initial questionnaire leaked to public export")
			}
		}
	}
	for _, p := range cp.Perspectives {
		if bytes.Contains(data, []byte(p.Core)) {
			t.Fatal("private views leaked to public export")
		}
	}
}
