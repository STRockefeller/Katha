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
)

func TestPhaseTasksAreUniqueAndPrefixStable(t *testing.T) {
	for _, format := range []string{"plain", "xml"} {
		for _, views := range []bool{false, true} {
			t.Run(fmt.Sprintf("%s/views=%v", format, views), func(t *testing.T) {
				e := engine(t)
				spec := e.Scenario()
				spec.Play.PromptFormat = format
				spec.Play.PrivateViews = &views
				var prefix string
				seen := map[game.Phase]bool{}
				for e.View().Phase != game.Finished {
					v := e.View()
					seen[v.Phase] = true
					m := player.Model{Scenario: spec, State: e.Snapshot(), Config: llm.DefaultConfig(), Client: generator(func(ctx context.Context, r llm.Request) (llm.Result, error) {
						system, user := r.Messages[0].Content, r.Messages[1].Content
						var input struct {
							Task    string                  `json:"turn_guidance"`
							Players []struct{ Name string } `json:"players"`
						}
						if err := json.Unmarshal([]byte(user), &input); err != nil {
							t.Fatal(err)
						}
						if input.Task == "" || strings.Contains(system, input.Task) || strings.Contains(system, "<current_turn>") {
							t.Fatal("missing or duplicated phase task")
						}
						if !views && strings.Contains(input.Task, "仍須完整 private_views") {
							t.Fatal("views-off task requires opinions")
						}
						for _, p := range input.Players {
							if p.Name == "" {
								t.Fatal("fixed public name missing before setup")
							}
						}
						if strings.Index(user, `"turn_guidance"`) < strings.Index(user, `"identity_anchor"`) {
							t.Fatal("task must follow private identity")
						}
						at := strings.Index(system, "\n{\n")
						if at < 0 {
							t.Fatal("missing phase example")
						}
						if prefix == "" {
							prefix = system[:at]
						} else if system[:at] != prefix {
							t.Fatal("phase/player changed static prefix")
						}
						if v.Phase == game.FollowUp && (!strings.Contains(input.Task, "唯一方向") || !strings.Contains(input.Task, "pass")) {
							t.Fatal("follow-up lost strict direction or pass")
						}
						c, err := (player.Fake{}).Act(ctx, v)
						var out map[string]any
						json.Unmarshal([]byte(content(c)), &out)
						if v.Phase == game.Setup {
							if strings.Contains(system[at:], `"name":`) {
								t.Fatal("new setup example asks model to name character")
							}
						}
						if !views {
							delete(out, "private_views")
						}
						b, _ := json.Marshal(out)
						return llm.Result{Content: string(b)}, err
					})}
					c, err := m.Act(context.Background(), v)
					if err != nil {
						t.Fatal(err)
					}
					if v.Phase == game.Setup && c.Character.Name != v.Role.Name {
						t.Fatal("model missing fixed name")
					}
					c.ID = fmt.Sprint(c.Revision)
					if _, err := e.Apply(c); err != nil {
						t.Fatal(err)
					}
				}
				for _, phase := range []game.Phase{game.Setup, game.Answer, game.FollowUp, game.Reply, game.Finale} {
					if !seen[phase] {
						t.Fatalf("missing phase %s", phase)
					}
				}
			})
		}
	}
}

func TestModelCannotOverrideScenarioName(t *testing.T) {
	e := engine(t)
	v := e.View()
	c, _ := (player.Fake{}).Act(context.Background(), v)
	var out map[string]any
	json.Unmarshal([]byte(content(c)), &out)
	out["character"].(map[string]any)["name"] = "擅自改名"
	b, _ := json.Marshal(out)
	calls := 0
	m := player.Model{Scenario: e.Scenario(), State: e.Snapshot(), Config: llm.DefaultConfig(), Client: generator(func(context.Context, llm.Request) (llm.Result, error) {
		calls++
		return llm.Result{Content: string(b)}, nil
	})}
	if _, err := m.Act(context.Background(), v); err == nil || calls != 1 {
		t.Fatal("renaming accepted or regenerated story")
	}
}
