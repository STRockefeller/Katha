package player_test

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"testing"

	"katha/internal/game"
	"katha/internal/llm"
	"katha/internal/player"
	"katha/internal/scenario"
)

type generator func(context.Context, llm.Request) (llm.Result, error)

func (g generator) Generate(ctx context.Context, r llm.Request) (llm.Result, error) { return g(ctx, r) }
func engine(t *testing.T) *game.Engine {
	t.Helper()
	s, err := scenario.LoadFile("../../docs/examples/scenario.yaml")
	if err != nil {
		t.Fatal(err)
	}
	probability := 1.0
	s.Play = &game.PlayOptions{FollowUpProbability: &probability}
	s.Cards = append(s.Cards, game.Card{ID: "unused", Text: "UNSEEN_CARD_SECRET"})
	e, err := game.New(s, []game.Player{{ID: "a", RoleID: "debtor"}, {ID: "b", RoleID: "navigator"}, {ID: "c", RoleID: "passenger"}}, 1)
	if err != nil {
		t.Fatal(err)
	}
	return e
}
func content(c game.Command) string {
	v := map[string]any{"action": c.Action}
	var others []llm.Opinion
	for _, id := range []string{"a", "b", "c"} {
		if id != c.PlayerID {
			others = append(others, llm.Opinion{PlayerID: id, Opinion: "尚待認識"})
		}
	}
	v["private_views"] = map[string]any{"core": "我對船長仍抱有疑慮。", "players": others}
	if c.Action == game.CreateCharacter {
		v["character"] = map[string]any{"name": c.Character.Name, "answers": c.Character.Answers, "goal": c.Character.Goal, "boundary": c.Character.Boundary}
	} else if c.Action != game.Pass {
		v["text"] = c.Text
	}
	data, _ := json.Marshal(v)
	return string(data)
}
func TestModelFullGameAndPublicContext(t *testing.T) {
	e := engine(t)
	calls := 0
	seen := map[game.Phase]bool{}
	for e.View().Phase != game.Finished {
		v := e.View()
		seen[v.Phase] = true
		client := generator(func(ctx context.Context, r llm.Request) (llm.Result, error) {
			calls++
			if len(r.Messages) != 2 || r.Messages[0].Role != "system" || r.Messages[1].Role != "user" {
				t.Fatal("incorrect message boundary")
			}
			system := r.Messages[0].Content
			start := strings.Index(system, "\n{\n")
			end := strings.LastIndex(system, "\n玩家的額外演繹指示：")
			if start < 0 || end <= start {
				t.Fatal("missing complete example")
			}
			var example map[string]any
			if json.NewDecoder(strings.NewReader(system[start+1:])).Decode(&example) != nil || example["private_views"] == nil || example["action"] == nil {
				t.Fatal("phase example omits required fields")
			}
			if strings.Contains(r.Messages[1].Content, "UNSEEN_CARD_SECRET") || strings.Contains(r.Messages[1].Content, "NextDraw") || strings.Contains(r.Messages[1].Content, "Deck") {
				t.Fatal("future state leaked")
			}
			var input struct {
				Records []json.RawMessage `json:"accepted_story"`
				Players []json.RawMessage `json:"players"`
			}
			if err := json.Unmarshal([]byte(r.Messages[1].Content), &input); err != nil {
				t.Fatal(err)
			}
			publicCount := 0
			for _, r := range e.Snapshot().Records {
				if r.Action != game.CreateCharacter && !(e.Snapshot().SealedFinale && v.Phase == game.Finale && r.Action == game.Conclude) {
					publicCount++
				}
			}
			if len(input.Records) != publicCount || len(input.Players) != 3 {
				t.Fatal("history was omitted or truncated")
			}
			c, err := (player.Fake{}).Act(ctx, v)
			return llm.Result{Content: content(c), Usage: llm.Usage{TotalTokens: 15}}, err
		})
		observed := false
		m := player.Model{Client: client, Config: llm.DefaultConfig(), Instructions: "distinct voice", Scenario: e.Scenario(), State: e.Snapshot(), Observe: func(u llm.Usage) { observed = u.TotalTokens == 15 }}
		c, err := m.Act(context.Background(), v)
		if err != nil {
			t.Fatal(err)
		}
		if !observed {
			t.Fatal("missing observation")
		}
		c.ID = fmt.Sprint(v.Revision)
		if _, err = e.Apply(c); err != nil {
			t.Fatal(err)
		}
	}
	if calls != len(e.Snapshot().Records) || !seen[game.Reply] || !seen[game.Finale] {
		t.Fatal("did not cover full game")
	}
}

func TestInvalidModelOperations(t *testing.T) {
	for _, tc := range []struct {
		name, body string
		setup      bool
	}{
		{"not JSON", "story", false}, {"extra document", `{"action":"answer","text":"a"} {}`, false},
		{"unknown field", `{"action":"answer","text":"a","rules":"new"}`, false},
		{"wrong action", `{"action":"conclude","text":"a"}`, false},
		{"empty answer", `{"action":"answer","text":" "}`, false},
		{"rewrite character", `{"action":"answer","text":"a","character":{"name":"b"}}`, false},
		{"bad character count", `{"action":"create_character","character":{"name":"a","answers":[]}}`, true},
		{"empty character answer", `{"action":"create_character","character":{"name":"a","answers":["","b"]}}`, true},
		{"extra character text", `{"action":"create_character","text":"extra","character":{"name":"a","answers":["a","b"]}}`, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			e := engine(t)
			if !tc.setup {
				for e.View().Phase == game.Setup {
					c, _ := (player.Fake{}).Act(context.Background(), e.View())
					c.ID = fmt.Sprint(e.View().Revision)
					if _, err := e.Apply(c); err != nil {
						t.Fatal(err)
					}
				}
			}
			body := tc.body
			var payload map[string]any
			if json.Unmarshal([]byte(body), &payload) == nil && payload != nil {
				var opinions []llm.Opinion
				for _, p := range e.Snapshot().Players {
					if p.ID != e.View().PlayerID {
						opinions = append(opinions, llm.Opinion{PlayerID: p.ID, Opinion: "尚待觀察"})
					}
				}
				payload["private_views"] = map[string]any{"core": "尚待觀察", "players": opinions}
				data, _ := json.Marshal(payload)
				body = string(data)
			}
			m := player.Model{Config: llm.DefaultConfig(), Scenario: e.Scenario(), State: e.Snapshot(), Client: generator(func(context.Context, llm.Request) (llm.Result, error) { return llm.Result{Content: body}, nil })}
			if _, err := m.Act(context.Background(), e.View()); err == nil {
				t.Fatal("invalid operation accepted")
			}
		})
	}
}
func TestInputAndOutputLimits(t *testing.T) {
	e := engine(t)
	calls := 0
	m := player.Model{Config: llm.DefaultConfig(), Scenario: e.Scenario(), State: e.Snapshot(), Client: generator(func(ctx context.Context, r llm.Request) (llm.Result, error) {
		calls++
		c, _ := (player.Fake{}).Act(ctx, e.View())
		return llm.Result{Content: content(c)}, nil
	})}
	m.Config.MaxInputBytes = 1
	if _, err := m.Act(context.Background(), e.View()); err == nil || calls != 0 {
		t.Fatal("input limit did not stop before API call")
	}
	m.Config = llm.DefaultConfig()
	m.Config.MaxOutputChars = 1
	if _, err := m.Act(context.Background(), e.View()); err == nil {
		t.Fatal("output limit ignored")
	}
}
