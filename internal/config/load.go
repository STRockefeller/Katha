// Package config loads execution settings separately from scenario resources.
package config

import (
	"bytes"
	"fmt"
	"io"
	"os"
	"strings"

	"go.yaml.in/yaml/v3"
	"katha/internal/llm"
	"katha/internal/session"
)

type seat struct {
	ID           string   `yaml:"id"`
	Backend      string   `yaml:"backend"`
	RoleID       string   `yaml:"role_id"`
	Model        string   `yaml:"model"`
	Instructions string   `yaml:"instructions"`
	Temperature  *float64 `yaml:"temperature"`
	MaxTokens    int      `yaml:"max_tokens"`
}

func LoadFile(path string) ([]session.PlayerConfig, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	data, err := io.ReadAll(io.LimitReader(f, (64<<10)+1))
	if err != nil {
		return nil, err
	}
	if len(data) > 64<<10 {
		return nil, fmt.Errorf("execution config exceeds 64 KiB")
	}
	raw := struct {
		Version int        `yaml:"schema_version"`
		LLM     llm.Config `yaml:"llm"`
		Players []seat     `yaml:"players"`
	}{LLM: llm.DefaultConfig()}
	d := yaml.NewDecoder(bytes.NewReader(data))
	d.KnownFields(true)
	if err = d.Decode(&raw); err != nil {
		return nil, fmt.Errorf("execution config: %w", err)
	}
	var extra any
	if err = d.Decode(&extra); err != io.EOF {
		return nil, fmt.Errorf("execution config must contain one YAML document")
	}
	if raw.Version != 1 {
		return nil, fmt.Errorf("execution config schema_version must be 1")
	}
	if len(raw.Players) == 0 {
		return nil, fmt.Errorf("execution config requires players")
	}
	var configs []session.PlayerConfig
	ids := map[string]bool{}
	humans := 0
	for i, p := range raw.Players {
		if strings.TrimSpace(p.ID) == "" || ids[p.ID] {
			return nil, fmt.Errorf("players[%d].id must be nonblank and unique", i)
		}
		ids[p.ID] = true
		if p.Backend != session.Manual && p.Backend != session.Fake && p.Backend != session.DeepSeek {
			return nil, fmt.Errorf("players[%d].backend must be manual, fake or deepseek", i)
		}
		if p.Backend == session.Manual {
			humans++
		}
		if humans > 1 {
			return nil, fmt.Errorf("at most one manual player is supported")
		}
		cfg := session.PlayerConfig{PlayerID: p.ID, Backend: p.Backend, RoleID: p.RoleID, Instructions: p.Instructions}
		if p.Backend == session.DeepSeek {
			cfg.Generation = raw.LLM
			if p.Model != "" {
				cfg.Generation.Model = p.Model
			}
			if p.Temperature != nil {
				cfg.Generation.Temperature = *p.Temperature
			}
			if p.MaxTokens != 0 {
				cfg.Generation.MaxTokens = p.MaxTokens
			}
			if err = cfg.Generation.Validate(); err != nil {
				return nil, fmt.Errorf("players[%d]: %w", i, err)
			}
		}
		configs = append(configs, cfg)
	}
	return configs, nil
}
