// Package llm defines provider-independent text generation contracts.
package llm

import (
	"context"
	"fmt"
	"math"
	"strings"
)

type Config struct {
	Model          string  `yaml:"model"`
	Temperature    float64 `yaml:"temperature"`
	MaxTokens      int     `yaml:"max_tokens"`
	TimeoutSeconds int     `yaml:"timeout_seconds"`
	MaxInputBytes  int     `yaml:"max_input_bytes"`
	MaxOutputChars int     `yaml:"max_output_chars"`
	MaxTurns       int     `yaml:"max_turns"`
}

func DefaultConfig() Config {
	return Config{Model: "deepseek-flash", Temperature: 0.8, MaxTokens: 2048, TimeoutSeconds: 90, MaxInputBytes: 128000, MaxOutputChars: 1200, MaxTurns: 24}
}
func (c Config) Validate() error {
	if strings.TrimSpace(c.Model) == "" {
		return fmt.Errorf("model is required")
	}
	if math.IsNaN(c.Temperature) || math.IsInf(c.Temperature, 0) || c.Temperature < 0 || c.Temperature > 2 {
		return fmt.Errorf("temperature must be between 0 and 2")
	}
	for _, f := range []struct {
		name       string
		value, max int
	}{{"max_tokens", c.MaxTokens, 393216}, {"timeout_seconds", c.TimeoutSeconds, 600}, {"max_input_bytes", c.MaxInputBytes, 4 << 20}, {"max_output_chars", c.MaxOutputChars, 20000}, {"max_turns", c.MaxTurns, 1000}} {
		if f.value < 1 || f.value > f.max {
			return fmt.Errorf("%s must be between 1 and %d", f.name, f.max)
		}
	}
	return nil
}

type Message struct {
	Role    string `json:"role"`
	Content string `json:"content"`
}
type Request struct {
	Config   Config
	Messages []Message
}
type Usage struct {
	FormatRepairs    int `json:",omitempty"`
	PromptTokens     int
	CompletionTokens int
	TotalTokens      int
	DurationMS       int64
}
type Result struct {
	Content string
	Usage   Usage
}
type Client interface {
	Generate(context.Context, Request) (Result, error)
}
