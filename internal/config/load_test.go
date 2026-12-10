package config_test

import (
	"os"
	"path/filepath"
	"testing"

	"katha/internal/config"
	"katha/internal/session"
)

func TestSampleAndOverrides(t *testing.T) {
	players, err := config.LoadFile("../../configs/deepseek.yaml")
	if err != nil {
		t.Fatal(err)
	}
	if len(players) != 3 || players[0].Backend != session.Manual || players[1].Instructions == players[2].Instructions || players[1].Generation.Model == "" {
		t.Fatal("bad sample")
	}
	path := filepath.Join(t.TempDir(), "config.yaml")
	data := "schema_version: 1\nplayers:\n  - id: ai\n    backend: deepseek\n    model: custom-model\n    temperature: 0\n    max_tokens: 512\n"
	if err = os.WriteFile(path, []byte(data), 0600); err != nil {
		t.Fatal(err)
	}
	players, err = config.LoadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if players[0].Generation.Model != "custom-model" || players[0].Generation.Temperature != 0 || players[0].Generation.MaxTokens != 512 || players[0].Generation.TimeoutSeconds != 90 {
		t.Fatal("override/default mismatch")
	}
}
func TestBadConfig(t *testing.T) {
	path := filepath.Join(t.TempDir(), "config.yaml")
	for _, data := range []string{
		"schema_version: 2\nplayers: []\n",
		"schema_version: 1\nplayers: []\n",
		"schema_version: 1\napi_key: never-store-this\n",
		"schema_version: 1\nllm:\n  max_tokens: -1\nplayers:\n  - id: ai\n    backend: deepseek\n",
		"schema_version: 1\nplayers: []\n---\nplayers: []\n",
		"schema_version: 1\nplayers:\n  - id: ai\n    backend: unsupported\n",
		"schema_version: 1\nplayers:\n  - id: ai\n    backend: fake\n  - id: ai\n    backend: fake\n",
		"schema_version: 1\nplayers:\n  - id: a\n    backend: manual\n  - id: b\n    backend: manual\n",
	} {
		if err := os.WriteFile(path, []byte(data), 0600); err != nil {
			t.Fatal(err)
		}
		if _, err := config.LoadFile(path); err == nil {
			t.Fatalf("bad config accepted: %s", data)
		}
	}
}
