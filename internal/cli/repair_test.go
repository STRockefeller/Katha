package cli

import (
	"bytes"
	"context"
	"encoding/json"
	"strings"
	"testing"

	"katha/internal/game"
	"katha/internal/llm"
	"katha/internal/player"
	"katha/internal/scenario"
	"katha/internal/session"
)

func TestFormatRepairThenSaveRetryDoesNotRegenerate(t *testing.T) {
	spec, err := scenario.LoadFile(fixtureResource(t))
	if err != nil {
		t.Fatal(err)
	}
	seats := []game.Player{{ID: "a", RoleID: "debtor"}, {ID: "b", RoleID: "navigator"}, {ID: "c", RoleID: "passenger"}}
	var cfg []session.PlayerConfig
	for _, p := range seats {
		cfg = append(cfg, session.PlayerConfig{PlayerID: p.ID, Backend: session.DeepSeek, Generation: llm.DefaultConfig()})
	}
	store := &failingStore{remainingFailures: 1}
	s, err := session.New(spec, seats, cfg, 1, store)
	if err != nil {
		t.Fatal(err)
	}
	calls := 0
	client := generateFunc(func(ctx context.Context, r llm.Request) (llm.Result, error) {
		calls++
		c, err := (player.Fake{}).Act(ctx, s.View())
		if err != nil {
			return llm.Result{}, err
		}
		body := wireCommand(c, "a", "b", "c")
		if calls == 1 {
			var obj map[string]json.RawMessage
			json.Unmarshal([]byte(body), &obj)
			delete(obj, "private_views")
			data, _ := json.Marshal(obj)
			body = string(data)
		}
		return llm.Result{Content: body, Usage: llm.Usage{PromptTokens: 10, CompletionTokens: 5, TotalTokens: 15}}, nil
	})
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	var out bytes.Buffer
	if err = playWithClient(ctx, s, newTerminal(ctx, strings.NewReader("retry\n"), &out), "test.json", client); err != nil {
		t.Fatal(err)
	}
	cp := s.Checkpoint()
	if calls != len(cp.State.Records)+1 || len(cp.Generations) != len(cp.State.Records) || cp.Generations[0].Usage.FormatRepairs != 1 || cp.Generations[0].Usage.TotalTokens != 30 {
		t.Fatal("repair/save duplicated calls or lost usage")
	}
	if strings.Count(out.String(), "正在補正輸出格式一次") != 1 {
		t.Fatal("repair was not visible or unbounded")
	}
	if _, err = session.Restore(cp, store); err != nil {
		t.Fatal(err)
	}
}

func TestFollowUpMenuMatchesAllowedActions(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	var out bytes.Buffer
	term := newTerminal(ctx, strings.NewReader("s\np\n"), &out)
	c, err := term.Act(ctx, game.View{Phase: game.FollowUp, PlayerID: "a", Allowed: []game.Action{game.Ask, game.Pass}})
	if err != nil || c.Action != game.Pass || strings.Contains(out.String(), "補充 [s]") {
		t.Fatal("new game offered legacy supplement", err, out.String())
	}
}
