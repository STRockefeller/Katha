package cli

import (
	"bytes"
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"go.yaml.in/yaml/v3"
	"katha/internal/game"
	"katha/internal/storage"
)

func TestProviderConfigAcceptsPlayerCountAndControllerFlags(t *testing.T) {
	factory, calls := mockDeepSeek(t, false)
	dir := t.TempDir()
	specData, err := os.ReadFile(fixtureResource(t))
	if err != nil {
		t.Fatal(err)
	}
	var spec game.Scenario
	if err = yaml.Unmarshal(specData, &spec); err != nil {
		t.Fatal(err)
	}
	spec.Players.Min = 2
	spec.Players.Max = 3
	specData, err = yaml.Marshal(spec)
	if err != nil {
		t.Fatal(err)
	}
	resource := filepath.Join(dir, "scenario.yaml")
	if err = os.WriteFile(resource, specData, 0600); err != nil {
		t.Fatal(err)
	}
	for _, n := range []string{"2", "3"} {
		var out bytes.Buffer
		save := filepath.Join(dir, "ai-"+n+".json")
		args := []string{"new", "-config", "../../docs/examples/llm.yaml", "-scenario", resource, "-personas", "../../docs/examples/personas.yaml", "-players", n, "-human-seat", "0", "-save", save}
		if err = runFastInternal(context.Background(), args, strings.NewReader(""), &out, factory); err != nil {
			t.Fatal(err, out.String())
		}
		cp, err := (storage.File{Path: save}).Load()
		if err != nil {
			t.Fatal(err)
		}
		if cp.State.Phase != game.Finished {
			t.Fatal("did not complete")
		}
		for i, p := range cp.State.Players {
			if p.Human || p.Persona.ID == "" || cp.Players[i].Backend != "deepseek" || cp.Players[i].Instructions != "" {
				t.Fatal("personality or controller still bound to provider settings")
			}
		}
	}
	if calls.Load() == 0 {
		t.Fatal("did not exercise model")
	}
}
func TestCommandLineOverridesProviderAndModel(t *testing.T) {
	factory, _ := mockDeepSeek(t, false)
	save := filepath.Join(t.TempDir(), "game.json")
	var out bytes.Buffer
	args := []string{"new", "-config", "../../docs/examples/llm.yaml", "-scenario", fixtureResource(t), "-backend", "fake", "-human-seat", "0", "-save", save}
	if err := runFastInternal(context.Background(), args, strings.NewReader(""), &out, factory); err != nil {
		t.Fatal(err)
	}
	cp, err := (storage.File{Path: save}).Load()
	if err != nil {
		t.Fatal(err)
	}
	if len(cp.Generations) != 0 {
		t.Fatal("fake override made model calls")
	}
	other := filepath.Join(t.TempDir(), "model.json")
	out.Reset()
	args = []string{"new", "-config", "../../docs/examples/llm.yaml", "-scenario", fixtureResource(t), "-model", "test-model-override", "-human-seat", "0", "-save", other}
	if err = runFastInternal(context.Background(), args, strings.NewReader(""), &out, factory); err != nil {
		t.Fatal(err)
	}
	cp, err = (storage.File{Path: other}).Load()
	if err != nil {
		t.Fatal(err)
	}
	for _, p := range cp.Players {
		if p.Generation.Model != "test-model-override" {
			t.Fatal("CLI model did not override profile")
		}
	}
}
