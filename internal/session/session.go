// Package session coordinates candidate operations and durable commits.
package session

import (
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"slices"

	"katha/internal/game"
	"katha/internal/llm"
	"katha/internal/llm/localllm"
)

const FormatVersion = 1
const (
	Manual   = "manual"
	Fake     = "fake"
	DeepSeek = "deepseek"
	LocalLLM = "localllm"
)

func IsModel(backend string) bool { return backend == DeepSeek || backend == LocalLLM }

type PlayerConfig struct {
	PlayerID     string
	Backend      string
	RoleID       string     `json:",omitempty"`
	Instructions string     `json:",omitempty"`
	Generation   llm.Config `json:",omitempty"`
	BaseURL      string     `json:",omitempty"`
	APIKeyEnv    string     `json:",omitempty"`
}
type Generation struct {
	CommandID string
	PlayerID  string
	Provider  string
	Model     string
	Usage     llm.Usage
}
type Checkpoint struct {
	FormatVersion  int               `json:"format_version"`
	GameID         string            `json:"game_id"`
	Seed           int64             `json:"seed"`
	Scenario       game.Scenario     `json:"scenario"`
	ScenarioSHA256 string            `json:"scenario_sha256"`
	Players        []PlayerConfig    `json:"players"`
	State          game.State        `json:"state"`
	Generations    []Generation      `json:"generations,omitempty"`
	Perspectives   []llm.Perspective `json:"perspectives,omitempty"`
}
type Store interface{ Save(Checkpoint) error }
type Session struct {
	checkpoint         Checkpoint
	engine             *game.Engine
	store              Store
	pending            *game.Engine
	pendingGeneration  *Generation
	pendingPerspective *llm.Perspective
}

var ErrPending = errors.New("an operation is waiting to be saved")

func HashScenario(s game.Scenario) string {
	data, _ := json.Marshal(s) // Scenario contains only JSON-safe concrete values.
	sum := sha256.Sum256(data)
	return hex.EncodeToString(sum[:])
}

func New(s game.Scenario, players []game.Player, configs []PlayerConfig, seed int64, store Store) (*Session, error) {
	e, err := game.New(s, players, seed)
	if err != nil {
		return nil, err
	}
	if store == nil {
		return nil, fmt.Errorf("a save store is required")
	}
	id := make([]byte, 16)
	if _, err = rand.Read(id); err != nil {
		return nil, err
	}
	cp := Checkpoint{FormatVersion: FormatVersion, GameID: hex.EncodeToString(id), Seed: seed,
		Scenario: e.Scenario(), ScenarioSHA256: HashScenario(s), Players: append([]PlayerConfig(nil), configs...), State: e.Snapshot()}
	if err = validateConfigs(cp); err != nil {
		return nil, err
	}
	if err = store.Save(cp); err != nil {
		return nil, fmt.Errorf("save new game: %w", err)
	}
	return &Session{checkpoint: cp, engine: e, store: store}, nil
}

func Restore(cp Checkpoint, store Store) (*Session, error) {
	if store == nil {
		return nil, fmt.Errorf("a save store is required")
	}
	if err := validateConfigs(cp); err != nil {
		return nil, err
	}
	e, err := game.Restore(cp.Scenario, cp.State)
	if err != nil {
		return nil, err
	}
	cp.Scenario = e.Scenario()
	cp.State = e.Snapshot()
	cp.Players = append([]PlayerConfig(nil), cp.Players...)
	cp.Generations = slices.Clone(cp.Generations)
	cp.Perspectives = clonePerspectives(cp.Perspectives)
	return &Session{checkpoint: cp, engine: e, store: store}, nil
}

func validateConfigs(cp Checkpoint) error {
	if cp.State.Narrative != nil && cp.State.Narrative.Seed != cp.Seed {
		return fmt.Errorf("narrative seed differs from game seed")
	}
	if cp.FormatVersion != FormatVersion {
		return fmt.Errorf("unsupported save format %d", cp.FormatVersion)
	}
	if len(cp.GameID) != 32 {
		return fmt.Errorf("invalid game ID")
	}
	if _, err := hex.DecodeString(cp.GameID); err != nil {
		return fmt.Errorf("invalid game ID: %w", err)
	}
	if HashScenario(cp.Scenario) != cp.ScenarioSHA256 {
		return fmt.Errorf("scenario snapshot checksum mismatch")
	}
	if len(cp.Players) != len(cp.State.Players) {
		return fmt.Errorf("saved player configuration count mismatch")
	}
	for i, cfg := range cp.Players {
		if cfg.PlayerID != cp.State.Players[i].ID {
			return fmt.Errorf("saved player configuration order mismatch")
		}
		if cfg.Backend != Manual && cfg.Backend != Fake && !IsModel(cfg.Backend) {
			return fmt.Errorf("unsupported player backend %q", cfg.Backend)
		}
		if cp.State.Players[i].Human != (cfg.Backend == Manual) {
			return fmt.Errorf("player backend does not match human seat")
		}
		if cfg.RoleID != "" && cfg.RoleID != cp.State.Players[i].RoleID {
			return fmt.Errorf("saved role configuration mismatch")
		}
		if cfg.Backend == LocalLLM {
			if err := localllm.ValidateKeyEnv(cfg.APIKeyEnv); err != nil {
				return err
			}
			if err := localllm.ValidateBaseURL(cfg.BaseURL); err != nil {
				return err
			}
		}
		if IsModel(cfg.Backend) {
			if err := cfg.Generation.Validate(); err != nil {
				return fmt.Errorf("player %s: %w", cfg.PlayerID, err)
			}
			maxTurns := 0
			for _, stage := range cp.Scenario.Stages {
				maxTurns += stage.Turns
			}
			if cp.Scenario.Ending.Mode == game.FixedTurns {
				maxTurns = cp.Scenario.Ending.AfterTurns
			}
			if cfg.Generation.MaxTurns < maxTurns {
				return fmt.Errorf("player %s: max_turns must cover this scenario's possible %d turns", cfg.PlayerID, maxTurns)
			}
		}
	}
	seen := map[string]bool{}
	for _, g := range cp.Generations {
		if seen[g.CommandID] {
			return fmt.Errorf("duplicate generation metadata")
		}
		seen[g.CommandID] = true
		if g.Usage.PromptTokens < 0 || g.Usage.CompletionTokens < 0 || g.Usage.TotalTokens < 0 || g.Usage.DurationMS < 0 || g.Usage.FormatRepairs < 0 || g.Usage.FormatRepairs > 1 {
			return fmt.Errorf("invalid generation usage")
		}
		valid := false
		for _, r := range cp.State.Records {
			if r.CommandID == g.CommandID && r.PlayerID == g.PlayerID {
				for _, cfg := range cp.Players {
					if cfg.PlayerID == g.PlayerID && IsModel(cfg.Backend) && g.Provider == cfg.Backend && g.Model == cfg.Generation.Model {
						valid = true
					}
				}
			}
		}
		if !valid {
			return fmt.Errorf("generation metadata does not match an accepted LLM operation")
		}
	}
	owners := map[string]bool{}
	var roster []string
	for _, p := range cp.State.Players {
		roster = append(roster, p.ID)
	}
	for _, p := range cp.Perspectives {
		if owners[p.PlayerID] || p.ThroughRevision >= cp.State.Revision || p.ThroughRevision >= uint64(len(cp.State.Records)) || cp.State.Records[p.ThroughRevision].PlayerID != p.PlayerID {
			return fmt.Errorf("invalid private perspective revision/owner")
		}
		owners[p.PlayerID] = true
		model := false
		for _, cfg := range cp.Players {
			if cfg.PlayerID == p.PlayerID && IsModel(cfg.Backend) {
				model = true
			}
		}
		if !model {
			return fmt.Errorf("private perspective requires an LLM owner")
		}
		if err := p.Validate(roster); err != nil {
			return err
		}
	}
	return nil
}
func clonePerspectives(ps []llm.Perspective) []llm.Perspective {
	ps = slices.Clone(ps)
	for i := range ps {
		ps[i] = ps[i].Clone()
	}
	return ps
}
func (s *Session) Perspective(id string) llm.Perspective {
	for _, p := range s.checkpoint.Perspectives {
		if p.PlayerID == id {
			return p.Clone()
		}
	}
	return llm.Perspective{}
}

func (s *Session) View() game.View         { return s.engine.View() }
func (s *Session) Snapshot() game.State    { return s.engine.Snapshot() }
func (s *Session) Scenario() game.Scenario { return s.engine.Scenario() }
func (s *Session) Backend(id string) string {
	for _, p := range s.checkpoint.Players {
		if p.PlayerID == id {
			return p.Backend
		}
	}
	return ""
}
func (s *Session) CommandID() string {
	return fmt.Sprintf("%s-%d", s.checkpoint.GameID, s.engine.Snapshot().Revision)
}
func (s *Session) HasPending() bool { return s.pending != nil }
func (s *Session) PlayerConfig(id string) PlayerConfig {
	for _, cfg := range s.checkpoint.Players {
		if cfg.PlayerID == id {
			return cfg
		}
	}
	return PlayerConfig{}
}
func (s *Session) Checkpoint() Checkpoint {
	cp := s.checkpoint
	cp.Scenario = s.engine.Scenario()
	cp.State = s.engine.Snapshot()
	cp.Players = append([]PlayerConfig(nil), cp.Players...)
	cp.Generations = slices.Clone(cp.Generations)
	cp.Perspectives = clonePerspectives(cp.Perspectives)
	return cp
}

// Submit retains a failed candidate in memory, without advancing the committed
// engine. RetrySave reuses it and never asks a player to generate again.
func (s *Session) Submit(c game.Command) error {
	return s.submit(c, nil, nil)
}
func (s *Session) SubmitGenerated(c game.Command, usage llm.Usage) error {
	return s.submitGenerated(c, usage, nil)
}
func (s *Session) SubmitGeneratedWithPerspective(c game.Command, usage llm.Usage, p llm.Perspective) error {
	var roster []string
	for _, player := range s.engine.Snapshot().Players {
		roster = append(roster, player.ID)
	}
	if p.PlayerID != c.PlayerID || p.ThroughRevision != c.Revision {
		return fmt.Errorf("private perspective does not match operation")
	}
	if err := p.Validate(roster); err != nil {
		return err
	}
	p = p.Clone()
	return s.submitGenerated(c, usage, &p)
}
func (s *Session) submitGenerated(c game.Command, usage llm.Usage, p *llm.Perspective) error {
	cfg := s.PlayerConfig(c.PlayerID)
	if !IsModel(cfg.Backend) {
		return fmt.Errorf("generation is only valid for LLM players")
	}
	if usage.PromptTokens < 0 || usage.CompletionTokens < 0 || usage.TotalTokens < 0 || usage.DurationMS < 0 || usage.FormatRepairs < 0 || usage.FormatRepairs > 1 {
		return fmt.Errorf("invalid generation usage")
	}
	return s.submit(c, &Generation{CommandID: c.ID, PlayerID: c.PlayerID, Provider: cfg.Backend, Model: cfg.Generation.Model, Usage: usage}, p)
}
func (s *Session) submit(c game.Command, generation *Generation, p *llm.Perspective) error {
	if s.pending != nil {
		return ErrPending
	}
	candidate := s.engine.Clone()
	if _, err := candidate.Apply(c); err != nil {
		return err
	}
	s.pending = candidate
	s.pendingGeneration = generation
	s.pendingPerspective = p
	return s.RetrySave()
}
func (s *Session) RetrySave() error {
	if s.pending == nil {
		return nil
	}
	cp := s.checkpoint
	cp.State = s.pending.Snapshot()
	if s.pendingGeneration != nil {
		cp.Generations = append(slices.Clone(cp.Generations), *s.pendingGeneration)
	}
	if s.pendingPerspective != nil {
		cp.Perspectives = clonePerspectives(cp.Perspectives)
		replaced := false
		for i := range cp.Perspectives {
			if cp.Perspectives[i].PlayerID == s.pendingPerspective.PlayerID {
				cp.Perspectives[i] = s.pendingPerspective.Clone()
				replaced = true
			}
		}
		if !replaced {
			cp.Perspectives = append(cp.Perspectives, s.pendingPerspective.Clone())
		}
	}
	if err := s.store.Save(cp); err != nil {
		return fmt.Errorf("save operation: %w", err)
	}
	s.engine = s.pending
	s.pending = nil
	s.pendingGeneration = nil
	s.pendingPerspective = nil
	s.checkpoint = cp
	return nil
}
