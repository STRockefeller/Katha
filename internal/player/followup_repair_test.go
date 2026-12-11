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

func followUpEngine(t *testing.T) *game.Engine {
	t.Helper()
	e := engine(t)
	for e.View().Phase != game.FollowUp {
		c, _ := (player.Fake{}).Act(context.Background(), e.View())
		c.ID = fmt.Sprint(c.Revision)
		if _, err := e.Apply(c); err != nil {
			t.Fatal(err)
		}
	}
	return e
}

func missingAskContent(c game.Command) string {
	var raw map[string]any
	json.Unmarshal([]byte(content(c)), &raw)
	delete(raw, "text")
	b, _ := json.Marshal(raw)
	return string(b)
}

func TestFollowUpExampleIncludesRequiredText(t *testing.T) {
	e := followUpEngine(t)
	v := e.View()
	m := player.Model{Scenario: e.Scenario(), State: e.Snapshot(), Config: llm.DefaultConfig(), Client: generator(func(_ context.Context, r llm.Request) (llm.Result, error) {
		system := r.Messages[0].Content
		start := strings.Index(system, "\n{\n")
		if start < 0 {
			t.Fatal("example missing")
		}
		var example struct {
			Action string `json:"action"`
			Text   string `json:"text"`
		}
		if err := json.NewDecoder(strings.NewReader(system[start+1:])).Decode(&example); err != nil {
			t.Fatal(err)
		}
		if example.Action != "ask" || strings.TrimSpace(example.Text) == "" {
			t.Fatal("ask example must demonstrate its required text")
		}
		c, _ := (player.Fake{}).Act(context.Background(), v)
		return llm.Result{Content: content(c)}, nil
	})}
	if _, err := m.Act(context.Background(), v); err != nil {
		t.Fatal(err)
	}
}

func TestMissingAskTextGetsOnlyOneTargetedRepair(t *testing.T) {
	for _, mode := range []string{"filled", "still_missing", "changed_action"} {
		t.Run(mode, func(t *testing.T) {
			e := followUpEngine(t)
			v := e.View()
			c, _ := (player.Fake{}).Act(context.Background(), v)
			first := missingAskContent(c)
			calls := 0
			m := player.Model{Scenario: e.Scenario(), State: e.Snapshot(), Config: llm.DefaultConfig(), Client: generator(func(_ context.Context, r llm.Request) (llm.Result, error) {
				calls++
				if calls == 1 {
					return llm.Result{Content: first}, nil
				}
				if calls > 2 {
					t.Fatal("unbounded repair")
				}
				if r.Config.Temperature != 0 || r.Messages[2].Content != first || !strings.Contains(r.Messages[3].Content, "你已選擇 action=ask") {
					t.Fatal("repair did not preserve context or target missing text")
				}
				if mode == "still_missing" {
					return llm.Result{Content: first}, nil
				}
				if mode == "changed_action" {
					c.Action = game.Pass
					c.Text = ""
				} else {
					c.Text = "隱瞞航路差異，會讓誰承擔危險？"
				}
				return llm.Result{Content: content(c)}, nil
			})}
			got, err := m.Act(context.Background(), v)
			if calls != 2 {
				t.Fatal("expected one repair", calls)
			}
			if mode == "filled" {
				if err != nil || got.Action != game.Ask || got.Text != c.Text {
					t.Fatal("question not repaired", err)
				}
			} else if err == nil {
				t.Fatal("invalid repair was accepted")
			}
			if mode == "changed_action" && !strings.Contains(err.Error(), "repair_changed_action") {
				t.Fatal("action change not diagnosed", err)
			}
			if e.Snapshot().Revision != v.Revision {
				t.Fatal("model generation advanced state")
			}
		})
	}
}

func TestEmptyMainAnswerIsNotRegeneratedByAskRepair(t *testing.T) {
	e := engine(t)
	for e.View().Phase == game.Setup {
		c, _ := (player.Fake{}).Act(context.Background(), e.View())
		c.ID = fmt.Sprint(c.Revision)
		if _, err := e.Apply(c); err != nil {
			t.Fatal(err)
		}
	}
	v := e.View()
	c, _ := (player.Fake{}).Act(context.Background(), v)
	c.Text = ""
	calls := 0
	m := player.Model{Scenario: e.Scenario(), State: e.Snapshot(), Config: llm.DefaultConfig(), Client: generator(func(_ context.Context, _ llm.Request) (llm.Result, error) {
		calls++
		return llm.Result{Content: content(c)}, nil
	})}
	if _, err := m.Act(context.Background(), v); err == nil || calls != 1 {
		t.Fatal("ask repair affected empty main answer", err, calls)
	}
}

func TestFollowUpPassRemainsAValidSingleCall(t *testing.T) {
	e := followUpEngine(t)
	v := e.View()
	c, _ := (player.Fake{}).Act(context.Background(), v)
	c.Action = game.Pass
	c.Text = ""
	calls := 0
	m := player.Model{Scenario: e.Scenario(), State: e.Snapshot(), Config: llm.DefaultConfig(), Client: generator(func(_ context.Context, _ llm.Request) (llm.Result, error) {
		calls++
		return llm.Result{Content: content(c)}, nil
	})}
	got, err := m.Act(context.Background(), v)
	if err != nil || got.Action != game.Pass || got.Text != "" || calls != 1 {
		t.Fatal("pass was changed or unnecessarily repaired", err, calls)
	}
}
