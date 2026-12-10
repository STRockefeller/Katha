// Package config loads provider settings and provider-independent personality resources.
package config

import (
	"bytes"
	"fmt"
	"go.yaml.in/yaml/v3"
	"io"
	"katha/internal/game"
	"katha/internal/llm"
	"katha/internal/llm/localllm"
	"os"
)

type Profile struct {
	SchemaVersion int        `yaml:"schema_version"`
	Provider      string     `yaml:"provider"`
	LLM           Generation `yaml:"llm"`
	BaseURL       string     `yaml:"base_url,omitempty"`
	APIKeyEnv     string     `yaml:"api_key_env,omitempty"`
}

// Generation contains only provider/generation settings. Turn limits belong
// to game startup, not to a provider profile.
type Generation struct {
	Model          string  `yaml:"model"`
	Temperature    float64 `yaml:"temperature"`
	MaxTokens      int     `yaml:"max_tokens"`
	TimeoutSeconds int     `yaml:"timeout_seconds"`
	MaxInputBytes  int     `yaml:"max_input_bytes"`
	MaxOutputChars int     `yaml:"max_output_chars"`
}

func (p Profile) Settings() llm.Config {
	c := llm.DefaultConfig()
	g := p.LLM
	c.Model = g.Model
	c.Temperature = g.Temperature
	c.MaxTokens = g.MaxTokens
	c.TimeoutSeconds = g.TimeoutSeconds
	c.MaxInputBytes = g.MaxInputBytes
	c.MaxOutputChars = g.MaxOutputChars
	return c
}

func LoadFile(path string) (Profile, error) {
	d := llm.DefaultConfig()
	p := Profile{LLM: Generation{"", d.Temperature, d.MaxTokens, d.TimeoutSeconds, d.MaxInputBytes, d.MaxOutputChars}}
	if err := decodeFile(path, &p); err != nil {
		return Profile{}, fmt.Errorf("LLM settings v2 do not contain players; see docs/llm-config.md: %w", err)
	}
	if p.SchemaVersion != 2 {
		return Profile{}, fmt.Errorf("LLM settings require schema_version: 2; choose players and controllers with CLI flags")
	}
	if p.Provider != "deepseek" && p.Provider != "localllm" {
		return Profile{}, fmt.Errorf("provider %q is not implemented; currently supported: deepseek, localllm", p.Provider)
	}
	if p.Provider == "localllm" {
		if err := localllm.ValidateKeyEnv(p.APIKeyEnv); err != nil {
			return Profile{}, err
		}
		if p.BaseURL == "" {
			p.BaseURL = localllm.DefaultBaseURL
		}
		if err := localllm.ValidateBaseURL(p.BaseURL); err != nil {
			return Profile{}, err
		}
		if p.LLM.Model == "" {
			p.LLM.Model = localllm.DefaultModel
		}
	} else {
		if p.BaseURL != "" || p.APIKeyEnv != "" {
			return Profile{}, fmt.Errorf("base_url/api_key_env 目前只供 localllm 使用")
		}
		if p.LLM.Model == "" {
			p.LLM.Model = d.Model
		}
	}
	if err := p.Settings().Validate(); err != nil {
		return Profile{}, err
	}
	return p, nil
}
func LoadPersonasFile(path string) ([]game.Persona, error) {
	var resource struct {
		SchemaVersion int            `yaml:"schema_version"`
		Personas      []game.Persona `yaml:"personas"`
	}
	if err := decodeFile(path, &resource); err != nil {
		return nil, fmt.Errorf("personality pool: %w", err)
	}
	if resource.SchemaVersion != 1 {
		return nil, fmt.Errorf("persona schema_version must be 1")
	}
	if err := game.ValidatePersonas(resource.Personas); err != nil {
		return nil, err
	}
	return resource.Personas, nil
}
func decodeFile(path string, target any) error {
	f, err := os.Open(path)
	if err != nil {
		return err
	}
	defer f.Close()
	data, err := io.ReadAll(io.LimitReader(f, (64<<10)+1))
	if err != nil {
		return err
	}
	if len(data) > 64<<10 {
		return fmt.Errorf("configuration exceeds 64 KiB")
	}
	d := yaml.NewDecoder(bytes.NewReader(data))
	d.KnownFields(true)
	if err = d.Decode(target); err != nil {
		return err
	}
	var extra any
	if err = d.Decode(&extra); err != io.EOF {
		return fmt.Errorf("configuration must contain exactly one YAML document")
	}
	return nil
}
