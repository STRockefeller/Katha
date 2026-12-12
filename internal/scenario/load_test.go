package scenario_test

import (
	"errors"
	"os"
	"strings"
	"testing"

	"go.yaml.in/yaml/v3"
	"katha/internal/game"
	"katha/internal/scenario"
)

func valid(t *testing.T) game.Scenario {
	t.Helper()
	s, err := scenario.LoadFile("../../docs/examples/scenario.yaml")
	if err != nil {
		t.Fatal(err)
	}
	return s
}
func TestExampleAndEndingVariant(t *testing.T) {
	s := valid(t)
	if s.Title != "最後的航程" {
		t.Fatal("UTF-8 title lost")
	}
	s.Ending = game.Ending{Mode: game.EndingCard, AfterQuestionCards: 3, FinalQuestion: "你留下嗎？"}
	data, err := yaml.Marshal(s)
	if err != nil {
		t.Fatal(err)
	}
	if _, err = scenario.Load(strings.NewReader(string(data))); err != nil {
		t.Fatal(err)
	}
}
func TestSemanticValidation(t *testing.T) {
	cases := []struct {
		name, path string
		change     func(*game.Scenario)
	}{
		{"version", "schema_version", func(s *game.Scenario) { s.SchemaVersion = 2 }},
		{"blank title", "title", func(s *game.Scenario) { s.Title = " " }},
		{"blank role name", "roles[0].name", func(s *game.Scenario) { s.Roles[0].Name = " " }},
		{"limits", "players", func(s *game.Scenario) { s.Players.Min = 1 }},
		{"too few roles", "roles", func(s *game.Scenario) { s.Roles = s.Roles[:2] }},
		{"duplicate role", "roles[1].id", func(s *game.Scenario) { s.Roles[1].ID = s.Roles[0].ID }},
		{"empty prompts", "roles[0].prompts", func(s *game.Scenario) { s.Roles[0].Prompts = nil }},
		{"blank prompt", "roles[0].prompts[0]", func(s *game.Scenario) { s.Roles[0].Prompts[0] = "" }},
		{"duplicate card", "cards[1].id", func(s *game.Scenario) { s.Cards[1].ID = s.Cards[0].ID }},
		{"blank card", "cards[0].text", func(s *game.Scenario) { s.Cards[0].Text = "" }},
		{"empty stages", "stages", func(s *game.Scenario) { s.Stages = nil }},
		{"duplicate stage", "stages[1].id", func(s *game.Scenario) { s.Stages[1].ID = s.Stages[0].ID }},
		{"unknown draw", "stages[0].draw", func(s *game.Scenario) { s.Stages[0].Draw = "script" }},
		{"empty stage", "stages[0].turns", func(s *game.Scenario) { s.Stages[0].Turns = 0 }},
		{"insufficient cards", "stages[0].turns", func(s *game.Scenario) { s.Stages[0].Turns = 4 }},
		{"unknown card", "stages[0].deck[0]", func(s *game.Scenario) { s.Stages[0].Deck[0] = "missing" }},
		{"duplicate reference", "stages[1].deck[0]", func(s *game.Scenario) { s.Stages[1].Deck[0] = s.Stages[0].Deck[0] }},
		{"unreachable ending", "ending.after_turns", func(s *game.Scenario) { s.Ending.AfterTurns = 7 }},
		{"zero turns", "ending.after_turns", func(s *game.Scenario) { s.Ending.AfterTurns = 0 }},
		{"invalid ending", "ending.mode", func(s *game.Scenario) { s.Ending.Mode = "script" }},
		{"missing final question", "ending.final_question", func(s *game.Scenario) { s.Ending.FinalQuestion = "" }},
		{"mixed ending", "ending.after_question_cards", func(s *game.Scenario) { s.Ending.AfterQuestionCards = 1 }},
		{"marker outside deck", "ending.after_question_cards", func(s *game.Scenario) {
			s.Ending = game.Ending{Mode: game.EndingCard, AfterQuestionCards: 6, FinalQuestion: "結局"}
		}},
		{"negative marker", "ending.after_question_cards", func(s *game.Scenario) {
			s.Ending = game.Ending{Mode: game.EndingCard, AfterQuestionCards: -1, FinalQuestion: "結局"}
		}},
		{"marker with fixed count", "ending.after_turns", func(s *game.Scenario) {
			s.Ending = game.Ending{Mode: game.EndingCard, AfterTurns: 1, FinalQuestion: "結局"}
		}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			s := valid(t)
			tc.change(&s)
			data, err := yaml.Marshal(s)
			if err != nil {
				t.Fatal(err)
			}
			_, err = scenario.Load(strings.NewReader(string(data)))
			var validation *game.ValidationError
			if !errors.As(err, &validation) || validation.Path != tc.path {
				t.Fatalf("want %s, got %v", tc.path, err)
			}
		})
	}
}
func TestStrictDecode(t *testing.T) {
	data, err := yaml.Marshal(valid(t))
	if err != nil {
		t.Fatal(err)
	}
	base := string(data)
	for _, tc := range []struct{ name, input, contains string }{
		{"unknown field", base + "unexpected: true\n", "field unexpected"},
		{"nested unknown", strings.Replace(base, "min: 3", "typo: 3", 1), "field typo"},
		{"duplicate key", base + "title: repeated\n", "already defined"},
		{"extra document", base + "---\nfoo: bar\n", "exactly one"},
		{"malformed", "title: [", "decode scenario"},
		{"empty", "", "decode scenario"},
		{"oversized", strings.Repeat(" ", scenario.MaxBytes+1), "exceeds"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			_, err := scenario.Load(strings.NewReader(tc.input))
			if err == nil || !strings.Contains(err.Error(), tc.contains) {
				t.Fatalf("want %q error, got %v", tc.contains, err)
			}
		})
	}
}

func FuzzLoad(f *testing.F) {
	f.Add([]byte("schema_version: 1\n"))
	f.Add([]byte("a: &a [*a]\n"))
	f.Add([]byte("---\n---\n"))
	f.Fuzz(func(t *testing.T, b []byte) {
		if len(b) > 8192 {
			t.Skip()
		}
		_, _ = scenario.Load(strings.NewReader(string(b)))
	})
}

func TestPresetCompleteExampleHasFixedNames(t *testing.T) {
	data, err := os.ReadFile("../../presets/scenario-author.md")
	if err != nil {
		t.Fatal(err)
	}
	for _, block := range strings.Split(strings.ReplaceAll(string(data), "\r\n", "\n"), "```yaml\n")[1:] {
		example := strings.SplitN(block, "```", 2)[0]
		if !strings.Contains(example, "schema_version:") {
			continue
		}
		s, err := scenario.Load(strings.NewReader(example))
		if err != nil {
			t.Fatal("preset example is not executable", err)
		}
		for _, role := range s.Roles {
			if strings.TrimSpace(role.Name) == "" {
				t.Fatal("preset name missing")
			}
		}
		return
	}
	t.Fatal("preset has no complete YAML example")
}
