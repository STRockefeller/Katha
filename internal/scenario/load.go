// Package scenario strictly decodes YAML resources into game data.
package scenario

import (
	"bytes"
	"fmt"
	"io"
	"os"

	"go.yaml.in/yaml/v3"
	"katha/internal/game"
)

const MaxBytes = 4 << 20

func Load(r io.Reader) (game.Scenario, error) {
	var s game.Scenario
	data, err := io.ReadAll(io.LimitReader(r, MaxBytes+1))
	if err != nil {
		return s, fmt.Errorf("read scenario: %w", err)
	}
	if len(data) > MaxBytes {
		return s, fmt.Errorf("scenario exceeds %d bytes", MaxBytes)
	}
	d := yaml.NewDecoder(bytes.NewReader(data))
	d.KnownFields(true)
	if err = d.Decode(&s); err != nil {
		return game.Scenario{}, fmt.Errorf("decode scenario: %w", err)
	}
	var extra any
	if err = d.Decode(&extra); err != io.EOF {
		if err != nil {
			return game.Scenario{}, fmt.Errorf("decode trailing document: %w", err)
		}
		return game.Scenario{}, fmt.Errorf("scenario must contain exactly one YAML document")
	}
	if err = s.Validate(); err != nil {
		return game.Scenario{}, fmt.Errorf("validate scenario: %w", err)
	}
	return s, nil
}

func LoadFile(path string) (game.Scenario, error) {
	f, err := os.Open(path)
	if err != nil {
		return game.Scenario{}, err
	}
	defer f.Close()
	s, err := Load(f)
	if err != nil {
		return game.Scenario{}, fmt.Errorf("%s: %w", path, err)
	}
	return s, nil
}
