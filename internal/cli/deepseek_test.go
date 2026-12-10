package cli

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"

	"go.yaml.in/yaml/v3"
	"katha/internal/game"
	"katha/internal/llm"
	"katha/internal/llm/deepseek"
	"katha/internal/player"
	"katha/internal/scenario"
	"katha/internal/session"
	"katha/internal/storage"
)

func wireCommand(c game.Command, roster ...string) string {
	obj := map[string]any{"action": c.Action}
	var others []llm.Opinion
	for _, id := range roster {
		if id != c.PlayerID {
			others = append(others, llm.Opinion{PlayerID: id, Opinion: "我還在觀察此人的選擇。"})
		}
	}
	obj["private_views"] = map[string]any{"core": fmt.Sprintf("我對船長的看法已更新至 %d。", c.Revision), "players": others}
	if c.Action == game.CreateCharacter {
		obj["character"] = map[string]any{"name": c.Character.Name, "answers": c.Character.Answers, "goal": c.Character.Goal, "boundary": c.Character.Boundary}
	} else if c.Action != game.Pass {
		obj["text"] = c.Text
	}
	data, _ := json.Marshal(obj)
	return string(data)
}
func humanInput(c game.Command) string {
	if c.Action == game.CreateCharacter {
		return c.Character.Name + "\n" + strings.Join(c.Character.Answers, "\n") + "\n" + c.Character.Goal + "\n" + c.Character.Boundary + "\n"
	}
	if c.Action == game.Pass {
		return "p\n"
	}
	if c.Action == game.Ask {
		return "a\n" + c.Text + "\n"
	}
	if c.Action == game.Supplement {
		return "s\n" + c.Text + "\n"
	}
	return c.Text + "\n"
}
func fixtureResource(t *testing.T) string {
	t.Helper()
	p, err := filepath.Abs("../../docs/examples/scenario.yaml")
	if err != nil {
		t.Fatal(err)
	}
	return p
}

func mockDeepSeek(t *testing.T, failFirst bool) (func() (llm.Client, error), *atomic.Int64) {
	t.Helper()
	calls := &atomic.Int64{}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		n := calls.Add(1)
		if r.Header.Get("Authorization") != "Bearer mock-api-secret" {
			t.Error("missing authorization")
		}
		if failFirst && n == 1 {
			w.WriteHeader(429)
			fmt.Fprint(w, `{"error":"mock-api-secret"}`)
			return
		}
		var req struct {
			Messages []llm.Message `json:"messages"`
		}
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			t.Error(err)
			w.WriteHeader(500)
			return
		}
		var input struct {
			Revision uint64 `json:"revision"`
			Players  []struct {
				ID string `json:"id"`
			} `json:"players"`
			PlayerID string            `json:"current_player"`
			Role     game.Role         `json:"current_role"`
			Phase    game.Phase        `json:"phase"`
			Allowed  []game.Action     `json:"allowed_actions"`
			Records  []json.RawMessage `json:"accepted_story"`
		}
		if len(req.Messages) != 2 {
			t.Error("missing context")
			w.WriteHeader(500)
			return
		}
		if err := json.Unmarshal([]byte(req.Messages[1].Content), &input); err != nil {
			t.Error(err)
			w.WriteHeader(500)
			return
		}
		view := game.View{Revision: input.Revision, PlayerID: input.PlayerID, Role: input.Role, Phase: input.Phase, Allowed: input.Allowed}
		c, err := (player.Fake{}).Act(r.Context(), view)
		if err != nil {
			t.Error(err)
			w.WriteHeader(500)
			return
		}
		var roster []string
		for _, p := range input.Players {
			roster = append(roster, p.ID)
		}
		json.NewEncoder(w).Encode(map[string]any{"choices": []any{map[string]any{"message": map[string]any{"content": wireCommand(c, roster...)}, "finish_reason": "stop"}}, "usage": map[string]int{"prompt_tokens": 100 + len(input.Records), "completion_tokens": 20, "total_tokens": 120 + len(input.Records)}})
	}))
	t.Cleanup(server.Close)
	return func() (llm.Client, error) {
		return deepseek.New("mock-api-secret", server.URL+"/chat/completions", server.Client())
	}, calls
}

func TestHumanAndTwoLLMsCompleteHTTPGame(t *testing.T) {
	factory, calls := mockDeepSeek(t, false)
	dir := t.TempDir()
	save := filepath.Join(dir, "game.json")
	spec, err := scenario.LoadFile(fixtureResource(t))
	if err != nil {
		t.Fatal(err)
	}
	ps := []game.Player{{ID: "player-1", RoleID: "debtor", Human: true}, {ID: "player-2", RoleID: "navigator"}, {ID: "player-3", RoleID: "passenger"}}
	e, err := game.New(spec, ps, 1)
	if err != nil {
		t.Fatal(err)
	}
	var input strings.Builder
	for e.View().Phase != game.Finished {
		v := e.View()
		c, err := (player.Fake{}).Act(context.Background(), v)
		if err != nil {
			t.Fatal(err)
		}
		if v.PlayerID == "player-1" {
			input.WriteString(humanInput(c))
		}
		c.ID = fmt.Sprint(v.Revision)
		if _, err = e.Apply(c); err != nil {
			t.Fatal(err)
		}
	}
	var out bytes.Buffer
	args := []string{"new", "-scenario", fixtureResource(t), "-config", "../../docs/examples/llm.yaml", "-save", save}
	if err = runFastInternal(context.Background(), args, strings.NewReader(input.String()), &out, factory); err != nil {
		t.Fatal(err, out.String())
	}
	cp, err := (storage.File{Path: save}).Load()
	if err != nil {
		t.Fatal(err)
	}
	if cp.State.Phase != game.Finished || cp.State.CompletedTurns != 6 {
		t.Fatal("did not finish")
	}
	if int64(len(cp.Generations)) != calls.Load() || len(cp.Generations) == 0 {
		t.Fatal("missing usage records")
	}
	for _, g := range cp.Generations {
		if g.PlayerID == "player-1" || g.Usage.PromptTokens < 100 || g.Model == "" {
			t.Fatal("bad generation metadata")
		}
	}
	if len(cp.Perspectives) != 2 {
		t.Fatal("missing per-player private views")
	}
	for _, p := range cp.Perspectives {
		latest := -1
		for i, r := range cp.State.Records {
			if r.PlayerID == p.PlayerID {
				latest = i
			}
		}
		if p.ThroughRevision != uint64(latest) || !strings.Contains(p.Core, fmt.Sprint(latest)) {
			t.Fatal("private views did not update with latest turn")
		}
	}
	data, _ := os.ReadFile(save)
	if bytes.Contains(data, []byte("mock-api-secret")) || strings.Contains(out.String(), "mock-api-secret") {
		t.Fatal("credential leaked")
	}
	// Neither completed resume nor export needs a credential or an API call.
	noClient := func() (llm.Client, error) { t.Fatal("completed game attempted generation"); return nil, nil }
	before := calls.Load()
	if err = runFastInternal(context.Background(), []string{"resume", "-save", save}, strings.NewReader(""), &out, noClient); err != nil {
		t.Fatal(err)
	}
	if err = runFastInternal(context.Background(), []string{"export", "-save", save, "-out", filepath.Join(dir, "copy.md")}, strings.NewReader(""), &out, noClient); err != nil {
		t.Fatal(err)
	}
	if calls.Load() != before {
		t.Fatal("resumed saved answers were regenerated")
	}
}

func TestLLMFailureRetryAndEndingCard(t *testing.T) {
	factory, calls := mockDeepSeek(t, true)
	dir := t.TempDir()
	save := filepath.Join(dir, "game.json")
	spec, err := scenario.LoadFile(fixtureResource(t))
	if err != nil {
		t.Fatal(err)
	}
	spec.Ending = game.Ending{Mode: game.EndingCard, AfterQuestionCards: 3, FinalQuestion: "你會離開嗎？"}
	data, err := yaml.Marshal(spec)
	if err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(dir, "scenario.yaml")
	if err = os.WriteFile(path, data, 0600); err != nil {
		t.Fatal(err)
	}
	var out bytes.Buffer
	if err = runFastInternal(context.Background(), []string{"new", "-scenario", path, "-backend", "deepseek", "-human-seat", "0", "-save", save}, strings.NewReader("retry\n"), &out, factory); err != nil {
		t.Fatal(err, out.String())
	}
	cp, err := (storage.File{Path: save}).Load()
	if err != nil {
		t.Fatal(err)
	}
	if cp.State.Phase != game.Finished || int64(len(cp.State.Records))+1 != calls.Load() || len(cp.Generations) != len(cp.State.Records) {
		t.Fatal("failure changed state or duplicated an operation")
	}
	if !strings.Contains(out.String(), "HTTP 429") || strings.Contains(out.String(), "mock-api-secret") {
		t.Fatal("unsafe failure output")
	}
}

func TestQuitAfterAPIFailureAndResume(t *testing.T) {
	factory, calls := mockDeepSeek(t, true)
	save := filepath.Join(t.TempDir(), "game.json")
	var out bytes.Buffer
	if err := runFastInternal(context.Background(), []string{"new", "-scenario", fixtureResource(t), "-backend", "deepseek", "-human-seat", "0", "-save", save}, strings.NewReader("/quit\n"), &out, factory); err != nil {
		t.Fatal(err)
	}
	cp, err := (storage.File{Path: save}).Load()
	if err != nil {
		t.Fatal(err)
	}
	if cp.State.Revision != 0 || cp.State.Phase != game.Setup || len(cp.Generations) != 0 {
		t.Fatal("failed call accepted")
	}
	if err = runFastInternal(context.Background(), []string{"resume", "-save", save}, strings.NewReader(""), &out, factory); err != nil {
		t.Fatal(err, out.String())
	}
	cp, err = (storage.File{Path: save}).Load()
	if err != nil {
		t.Fatal(err)
	}
	if cp.State.Phase != game.Finished || int64(len(cp.Generations))+1 != calls.Load() {
		t.Fatal("resume did not use original state")
	}
}

func TestMissingKeyDoesNotCreateSave(t *testing.T) {
	t.Setenv("DEEPSEEK_API_KEY", "")
	save := filepath.Join(t.TempDir(), "game.json")
	var out bytes.Buffer
	if err := Run(context.Background(), []string{"new", "-scenario", fixtureResource(t), "-backend", "deepseek", "-save", save}, strings.NewReader(""), &out); err == nil {
		t.Fatal("missing key accepted")
	}
	if _, err := os.Stat(save); !os.IsNotExist(err) {
		t.Fatal("created save despite missing key")
	}
}

func TestGenerationSaveRetryDoesNotCallAPIAgain(t *testing.T) {
	spec, err := scenario.LoadFile(fixtureResource(t))
	if err != nil {
		t.Fatal(err)
	}
	ps := []game.Player{{ID: "a", RoleID: "debtor"}, {ID: "b", RoleID: "navigator"}, {ID: "c", RoleID: "passenger"}}
	var cfg []session.PlayerConfig
	for _, p := range ps {
		cfg = append(cfg, session.PlayerConfig{PlayerID: p.ID, Backend: session.DeepSeek, Generation: llm.DefaultConfig()})
	}
	store := &failingStore{remainingFailures: 1}
	s, err := session.New(spec, ps, cfg, 1, store)
	if err != nil {
		t.Fatal(err)
	}
	factory, calls := mockDeepSeek(t, false)
	client, err := factory()
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	var out bytes.Buffer
	if err = playWithClient(ctx, s, newTerminal(ctx, strings.NewReader("retry\n"), &out), "test.json", client); err != nil {
		t.Fatal(err)
	}
	if int64(len(s.Snapshot().Records)) != calls.Load() || len(s.Checkpoint().Generations) != len(s.Snapshot().Records) {
		t.Fatal("save retry regenerated or duplicated usage")
	}
	if _, err = session.Restore(s.Checkpoint(), store); err != nil {
		t.Fatal("generation metadata cannot be restored", err)
	}
}

type generateFunc func(context.Context, llm.Request) (llm.Result, error)

func (f generateFunc) Generate(ctx context.Context, r llm.Request) (llm.Result, error) {
	return f(ctx, r)
}

func TestMalformedGenerationDoesNotAdvanceBeforeRetry(t *testing.T) {
	spec, err := scenario.LoadFile(fixtureResource(t))
	if err != nil {
		t.Fatal(err)
	}
	ps := []game.Player{{ID: "a", RoleID: "debtor"}, {ID: "b", RoleID: "navigator"}, {ID: "c", RoleID: "passenger"}}
	var configs []session.PlayerConfig
	for _, p := range ps {
		configs = append(configs, session.PlayerConfig{PlayerID: p.ID, Backend: session.DeepSeek, Generation: llm.DefaultConfig()})
	}
	store := &failingStore{}
	s, err := session.New(spec, ps, configs, 1, store)
	if err != nil {
		t.Fatal(err)
	}
	calls := 0
	client := generateFunc(func(ctx context.Context, r llm.Request) (llm.Result, error) {
		calls++
		if calls == 1 {
			return llm.Result{Content: `{"action":"conclude","text":"cannot end now"}`}, nil
		}
		if calls == 2 && s.Snapshot().Revision != 0 {
			t.Fatal("invalid generation advanced state")
		}
		c, err := (player.Fake{}).Act(ctx, s.View())
		return llm.Result{Content: wireCommand(c, "a", "b", "c")}, err
	})
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	var out bytes.Buffer
	if err = playWithClient(ctx, s, newTerminal(ctx, strings.NewReader("retry\n"), &out), "test.json", client); err != nil {
		t.Fatal(err)
	}
	if calls != len(s.Snapshot().Records)+1 || len(s.Checkpoint().Generations) != len(s.Snapshot().Records) {
		t.Fatal("malformed response accepted or metadata duplicated")
	}
}

func runFastInternal(ctx context.Context, args []string, in io.Reader, out io.Writer, factory func() (llm.Client, error)) error {
	args = append([]string(nil), args...)
	if len(args) > 0 && (args[0] == "new" || args[0] == "resume") {
		args = append(args, "-auto-advance")
	}
	if len(args) > 0 && args[0] == "new" {
		args = append(args, "-seed", "1")
	}
	return run(ctx, args, in, out, factory)
}
