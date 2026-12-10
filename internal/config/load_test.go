package config_test

import (
	"katha/internal/config"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestProfileDefaultsAndOverrides(t *testing.T) {
	p, err := config.LoadFile("../../docs/examples/llm.yaml")
	if err != nil {
		t.Fatal(err)
	}
	if p.Provider != "deepseek" || p.LLM.Model == "" {
		t.Fatal("bad example")
	}
	path := filepath.Join(t.TempDir(), "llm.yaml")
	if err = os.WriteFile(path, []byte("schema_version: 2\nprovider: deepseek\nllm:\n  model: custom-model\n  temperature: 0\n  max_tokens: 512\n"), 0600); err != nil {
		t.Fatal(err)
	}
	p, err = config.LoadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if p.LLM.Model != "custom-model" || p.LLM.Temperature != 0 || p.LLM.MaxTokens != 512 || p.LLM.TimeoutSeconds != 90 {
		t.Fatal("defaults/overrides mismatch")
	}
}
func TestProfileRejectsSessionAndPersonalitySettings(t *testing.T) {
	path := filepath.Join(t.TempDir(), "llm.yaml")
	for _, data := range []string{
		"schema_version: 1\nplayers: []\n",
		"schema_version: 2\nprovider: deepseek\nplayers: []\n",
		"schema_version: 2\nprovider: deepseek\nhuman_seat: 0\n",
		"schema_version: 2\nprovider: deepseek\npersonas: []\n",
		"schema_version: 2\nprovider: deepseek\napi_key: secret\n",
		"schema_version: 2\nprovider: unsupported\n",
		"schema_version: 2\nprovider: deepseek\nllm:\n  max_tokens: -1\n",
		"schema_version: 2\nprovider: deepseek\n---\nfoo: bar\n",
	} {
		if err := os.WriteFile(path, []byte(data), 0600); err != nil {
			t.Fatal(err)
		}
		if _, err := config.LoadFile(path); err == nil {
			t.Fatalf("bad profile accepted: %s", data)
		}
	}
}
func TestPersonalityPool(t *testing.T) {
	ps, err := config.LoadPersonasFile("../../docs/examples/personas.yaml")
	if err != nil {
		t.Fatal(err)
	}
	if len(ps) != 3 || ps[0].Description == "" {
		t.Fatal("bad example")
	}
	path := filepath.Join(t.TempDir(), "personas.yaml")
	for _, data := range []string{
		"schema_version: 1\npersonas: []\n",
		"schema_version: 1\npersonas: [{id: a, title: A, description: test}, {id: a, title: B, description: test}]\n",
		"schema_version: 1\npersonas: [{id: a, title: A, description: test, backend: deepseek}]\n",
		"schema_version: 1\nplayers: []\n",
		strings.Repeat(" ", 65537),
	} {
		if err := os.WriteFile(path, []byte(data), 0600); err != nil {
			t.Fatal(err)
		}
		if _, err := config.LoadPersonasFile(path); err == nil {
			t.Fatal("invalid pool accepted")
		}
	}
}

func TestLocalProfileDefaultsAndValidation(t *testing.T) {
	p, err := config.LoadFile("../../docs/examples/localllm.yaml")
	if err != nil {
		t.Fatal(err)
	}
	if p.Provider != "localllm" || p.BaseURL != "http://127.0.0.1:8080/v1" || p.LLM.Model != "local-model" || p.LLM.TimeoutSeconds != 180 {
		t.Fatal("wrong local example")
	}
	path := filepath.Join(t.TempDir(), "local.yaml")
	if err = os.WriteFile(path, []byte("schema_version: 2\nprovider: localllm\n"), 0600); err != nil {
		t.Fatal(err)
	}
	p, err = config.LoadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if p.LLM.Model != "local-model" || p.BaseURL == "" {
		t.Fatal("cloud defaults leaked into local profile")
	}
	for _, data := range []string{
		"schema_version: 2\nprovider: localllm\nbase_url: file:///tmp\n",
		"schema_version: 2\nprovider: localllm\nbase_url: http://user:secret@localhost/v1\n",
		"schema_version: 2\nprovider: localllm\napi_key_env: a-secret-key-value\n",
		"schema_version: 2\nprovider: deepseek\nbase_url: http://localhost/v1\n",
	} {
		if err = os.WriteFile(path, []byte(data), 0600); err != nil {
			t.Fatal(err)
		}
		if _, err = config.LoadFile(path); err == nil {
			t.Fatal("bad local connection setting accepted")
		}
	}
}
