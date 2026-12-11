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

func TestTracePreservesEmptyTextFailureWithoutExtraCalls(t *testing.T) {
	e := engine(t)
	for e.View().Phase != game.FollowUp {
		c, _ := (player.Fake{}).Act(context.Background(), e.View())
		c.ID = fmt.Sprint(c.Revision)
		if _, err := e.Apply(c); err != nil {
			t.Fatal(err)
		}
	}
	v := e.View()
	c, _ := (player.Fake{}).Act(context.Background(), v)
	var raw map[string]any
	json.Unmarshal([]byte(content(c)), &raw)
	delete(raw, "text")
	data, _ := json.Marshal(raw)
	calls := 0
	var events []player.TraceEvent
	m := player.Model{DisableFormatRepair: true, Scenario: e.Scenario(), State: e.Snapshot(), Config: llm.DefaultConfig(), Trace: func(x player.TraceEvent) { events = append(events, x) }, Client: generator(func(_ context.Context, _ llm.Request) (llm.Result, error) {
		calls++
		return llm.Result{Content: string(data)}, nil
	})}
	_, err := m.Act(context.Background(), v)
	if err == nil || !strings.Contains(err.Error(), "empty_text") || calls != 1 {
		t.Fatal("debug changed failure behavior", err, calls)
	}
	foundRaw, foundFailure := false, false
	for _, event := range events {
		if event.Invocation == 0 || event.PlayerID != v.PlayerID || event.Revision != v.Revision {
			t.Fatal("missing trace context")
		}
		if event.Kind == "response" {
			foundRaw = event.Response.Content == string(data)
		}
		if event.Kind == "validation" {
			foundFailure = event.Code == "empty_text" && event.Status == "failed" && event.Command.Action == game.Ask && event.Command.Text == ""
		}
	}
	if !foundRaw || !foundFailure || events[len(events)-1].Kind != "operation_result" {
		t.Fatal("incomplete failure trace")
	}
}

func TestTraceLinksSingleFormatRepair(t *testing.T) {
	e := engine(t)
	v := e.View()
	c, _ := (player.Fake{}).Act(context.Background(), v)
	var raw map[string]any
	json.Unmarshal([]byte(content(c)), &raw)
	delete(raw, "private_views")
	first, _ := json.Marshal(raw)
	var events []player.TraceEvent
	calls := 0
	m := player.Model{Scenario: e.Scenario(), State: e.Snapshot(), Config: llm.DefaultConfig(), Trace: func(x player.TraceEvent) { events = append(events, x) }, Client: generator(func(_ context.Context, _ llm.Request) (llm.Result, error) {
		calls++
		if calls == 1 {
			return llm.Result{Content: string(first)}, nil
		}
		return llm.Result{Content: content(c)}, nil
	})}
	if _, err := m.Act(context.Background(), v); err != nil {
		t.Fatal(err)
	}
	requests := 0
	for _, event := range events {
		if event.Kind == "request" {
			requests++
			if event.Attempt != requests {
				t.Fatal("wrong attempt")
			}
			if event.Attempt == 2 && (event.Purpose != "format_repair" || len(event.Request.Messages) != 4) {
				t.Fatal("repair missing original output or feedback")
			}
		}
	}
	if calls != 2 || requests != 2 || events[len(events)-1].Status != "passed" {
		t.Fatal("repair not traced")
	}
}
