package cli

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"

	"katha/internal/game"
	"katha/internal/llm"
	"katha/internal/player"
	"katha/internal/session"
	"katha/internal/storage"
)

func TestLocalGameResumeAndRepairNeverUseCloud(t *testing.T) {
	t.Setenv("DEEPSEEK_API_KEY", "cloud-secret-must-not-leak")
	var calls atomic.Int64
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		n := calls.Add(1)
		if r.URL.Path != "/v1/chat/completions" || r.Header.Get("Authorization") != "" {
			t.Error("wrong route or cloud credential leaked")
		}
		var request struct {
			Messages []llm.Message `json:"messages"`
		}
		if err := json.NewDecoder(r.Body).Decode(&request); err != nil {
			t.Error(err)
			return
		}
		var in struct {
			Revision uint64        `json:"revision"`
			ID       string        `json:"current_player"`
			Role     game.Role     `json:"current_role"`
			Phase    game.Phase    `json:"phase"`
			Allowed  []game.Action `json:"allowed_actions"`
			Players  []struct {
				ID string `json:"id"`
			} `json:"players"`
		}
		if err := json.Unmarshal([]byte(request.Messages[1].Content), &in); err != nil {
			t.Error(err)
			return
		}
		c, err := (player.Fake{}).Act(r.Context(), game.View{Revision: in.Revision, PlayerID: in.ID, Role: in.Role, Phase: in.Phase, Allowed: in.Allowed})
		if err != nil {
			t.Error(err)
			return
		}
		var roster []string
		for _, p := range in.Players {
			roster = append(roster, p.ID)
		}
		body := wireCommand(c, roster...)
		if n == 1 {
			var obj map[string]json.RawMessage
			json.Unmarshal([]byte(body), &obj)
			delete(obj, "private_views")
			data, _ := json.Marshal(obj)
			body = string(data)
		}
		json.NewEncoder(w).Encode(map[string]any{"choices": []any{map[string]any{"message": map[string]string{"content": body}, "finish_reason": "stop"}}, "usage": map[string]int{"prompt_tokens": 10, "completion_tokens": 5, "total_tokens": 15}})
	}))
	defer server.Close()
	cloud := func() (llm.Client, error) { t.Fatal("local route called cloud factory"); return nil, nil }
	dir := t.TempDir()
	save := filepath.Join(dir, "local.json")
	var out bytes.Buffer
	args := []string{"new", "-scenario", fixtureResource(t), "-backend", "localllm", "-model", "local-model", "-base-url", server.URL + "/v1", "-human-seat", "0", "-seed", "42", "-save", save}
	if err := run(context.Background(), args, strings.NewReader("\n/quit\n"), &out, cloud); err != nil {
		t.Fatal(err, out.String())
	}
	cp, err := (storage.File{Path: save}).Load()
	if err != nil {
		t.Fatal(err)
	}
	if cp.State.Revision != 1 || calls.Load() != 2 || cp.Generations[0].Provider != session.LocalLLM || cp.Generations[0].Usage.FormatRepairs != 1 {
		t.Fatal("local repair/pause/metadata failed")
	}
	if err = runFastInternal(context.Background(), []string{"resume", "-save", save}, strings.NewReader(""), &out, cloud); err != nil {
		t.Fatal(err, out.String())
	}
	cp, err = (storage.File{Path: save}).Load()
	if err != nil {
		t.Fatal(err)
	}
	if cp.State.Phase != game.Finished || calls.Load() != int64(len(cp.State.Records)+1) {
		t.Fatal("local game did not finish or replayed saved generation")
	}
	for _, p := range cp.Players {
		if p.Backend != session.LocalLLM || p.BaseURL != server.URL+"/v1" {
			t.Fatal("local connection settings not saved")
		}
	}
	data, _ := os.ReadFile(save)
	if bytes.Contains(data, []byte("cloud-secret")) {
		t.Fatal("credential saved")
	}
	before := calls.Load()
	if err = runFastInternal(context.Background(), []string{"export", "-save", save, "-out", filepath.Join(dir, "story.md")}, strings.NewReader(""), &out, cloud); err != nil {
		t.Fatal(err)
	}
	if calls.Load() != before {
		t.Fatal("export generated")
	}
}
