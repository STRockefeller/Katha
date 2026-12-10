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

func answering(t *testing.T) *game.Engine {
	t.Helper()
	e := engine(t)
	for e.View().Phase == game.Setup {
		v := e.View()
		c, _ := (player.Fake{}).Act(context.Background(), v)
		c.ID = fmt.Sprint(v.Revision)
		if _, err := e.Apply(c); err != nil {
			t.Fatal(err)
		}
	}
	return e
}
func TestComplementaryObjectsAndFenceNeedNoAdditionalCall(t *testing.T) {
	e := answering(t)
	c, _ := (player.Fake{}).Act(context.Background(), e.View())
	var payload map[string]json.RawMessage
	if err := json.Unmarshal([]byte(content(c)), &payload); err != nil {
		t.Fatal(err)
	}
	views, _ := json.Marshal(map[string]json.RawMessage{"private_views": payload["private_views"]})
	delete(payload, "private_views")
	action, _ := json.Marshal(payload)
	for _, body := range []string{string(action) + "\n" + string(views), string(views) + "\n" + string(action), "```json\n" + content(c) + "\n```"} {
		calls := 0
		m := player.Model{Config: llm.DefaultConfig(), Scenario: e.Scenario(), State: e.Snapshot(), Client: generator(func(context.Context, llm.Request) (llm.Result, error) { calls++; return llm.Result{Content: body}, nil })}
		got, err := m.Act(context.Background(), e.View())
		if err != nil {
			t.Fatal(err)
		}
		if calls != 1 || got.Text != c.Text {
			t.Fatal("normalization retried or changed story")
		}
	}
}
func TestMissingViewsGetsTargetedRepairWithAggregatedUsage(t *testing.T) {
	e := answering(t)
	v := e.View()
	c, _ := (player.Fake{}).Act(context.Background(), v)
	c.Text = "這一段已生成的故事必須保留。"
	initial, _ := json.Marshal(map[string]any{"action": c.Action, "text": c.Text})
	calls, notices := 0, 0
	var observed llm.Usage
	m := player.Model{Config: llm.DefaultConfig(), Scenario: e.Scenario(), State: e.Snapshot(), Observe: func(u llm.Usage) { observed = u }, OnFormatRepair: func(code string) {
		notices++
		if code != "missing_private_views" {
			t.Fatal(code)
		}
	}, Client: generator(func(ctx context.Context, r llm.Request) (llm.Result, error) {
		calls++
		if calls == 1 {
			if len(r.Messages) != 2 {
				t.Fatal("unexpected initial request")
			}
			return llm.Result{Content: string(initial), Usage: llm.Usage{PromptTokens: 10, CompletionTokens: 5, TotalTokens: 15, DurationMS: 2}}, nil
		}
		if calls != 2 || len(r.Messages) != 4 || r.Messages[2].Content != string(initial) || !strings.Contains(r.Messages[3].Content, "missing_private_views") || r.Config.Temperature != 0 {
			t.Fatal("repair lacked precise feedback/low temperature")
		}
		return llm.Result{Content: content(c), Usage: llm.Usage{PromptTokens: 20, CompletionTokens: 10, TotalTokens: 30, DurationMS: 3}}, nil
	})}
	got, err := m.Act(context.Background(), v)
	if err != nil {
		t.Fatal(err)
	}
	if got.Text != c.Text || calls != 2 || notices != 1 || observed.FormatRepairs != 1 || observed.TotalTokens != 45 || observed.PromptTokens != 30 || observed.CompletionTokens != 15 || observed.DurationMS != 5 {
		t.Fatal("repair changed content or lost usage", observed)
	}
	if e.Snapshot().Revision != v.Revision {
		t.Fatal("generation advanced game state")
	}
}
func TestRepairBoundAndStoryPreservation(t *testing.T) {
	for _, tc := range []struct {
		name                              string
		disable, change, network, illegal bool
		wantCalls                         int
	}{
		{name: "still missing", wantCalls: 2}, {name: "changed story", change: true, wantCalls: 2}, {name: "disabled", disable: true, wantCalls: 1}, {name: "network", network: true, wantCalls: 1}, {name: "illegal action", illegal: true, wantCalls: 1},
	} {
		t.Run(tc.name, func(t *testing.T) {
			e := answering(t)
			v := e.View()
			c, _ := (player.Fake{}).Act(context.Background(), v)
			initial, _ := json.Marshal(map[string]any{"action": c.Action, "text": c.Text})
			calls := 0
			updated := false
			m := player.Model{Config: llm.DefaultConfig(), Scenario: e.Scenario(), State: e.Snapshot(), DisableFormatRepair: tc.disable, UpdatePerspective: func(llm.Perspective) { updated = true }, Client: generator(func(context.Context, llm.Request) (llm.Result, error) {
				calls++
				if tc.network {
					return llm.Result{}, fmt.Errorf("network unavailable")
				}
				if tc.illegal {
					return llm.Result{Content: `{"action":"conclude","text":"wrong phase"}`}, nil
				}
				if calls == 2 && tc.change {
					c.Text = "改寫的另一個故事"
					return llm.Result{Content: content(c)}, nil
				}
				return llm.Result{Content: string(initial)}, nil
			})}
			if _, err := m.Act(context.Background(), v); err == nil {
				t.Fatal("bad generation accepted")
			}
			if calls != tc.wantCalls || updated || e.Snapshot().Revision != v.Revision {
				t.Fatal("retry unbounded or invalid output committed")
			}
		})
	}
}
func TestConflictingOrDuplicateActionsAreNotRepaired(t *testing.T) {
	for _, body := range []string{`{"action":"answer","text":"a"}{"action":"pass"}`, `{"action":"answer","action":"pass","text":"a"}`, `{"action":"answer","text":"a"} {}`} {
		e := answering(t)
		calls := 0
		m := player.Model{Config: llm.DefaultConfig(), Scenario: e.Scenario(), State: e.Snapshot(), Client: generator(func(context.Context, llm.Request) (llm.Result, error) { calls++; return llm.Result{Content: body}, nil })}
		if _, err := m.Act(context.Background(), e.View()); err == nil || calls != 1 {
			t.Fatal("ambiguous output was accepted or automatically chosen")
		}
	}
}
