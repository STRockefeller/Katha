package cli

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"go.yaml.in/yaml/v3"
	"katha/internal/game"
	"katha/internal/llm"
	"katha/internal/player"
	"katha/internal/storage"
)

func TestDebugCapturesEmptyAskHTTPAndResumeWithoutCredentials(t *testing.T) {
	const secret = "local-test-debug-api-key"
	t.Setenv("KATHA_DEBUG_TEST_KEY", secret)
	calls := 0
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls++
		if r.Header.Get("Authorization") != "Bearer "+secret {
			t.Error("missing test authorization")
		}
		var request struct{ Messages []llm.Message }
		if err := json.NewDecoder(r.Body).Decode(&request); err != nil {
			t.Error(err)
			w.WriteHeader(400)
			return
		}
		var input struct {
			Revision uint64        `json:"revision"`
			PlayerID string        `json:"current_player"`
			Phase    game.Phase    `json:"phase"`
			Role     game.Role     `json:"current_role"`
			Allowed  []game.Action `json:"allowed_actions"`
			Players  []struct {
				ID string `json:"id"`
			} `json:"players"`
		}
		if err := json.Unmarshal([]byte(request.Messages[1].Content), &input); err != nil {
			t.Error(err)
			w.WriteHeader(400)
			return
		}
		v := game.View{Revision: input.Revision, PlayerID: input.PlayerID, Phase: input.Phase, Role: input.Role, Allowed: input.Allowed}
		c, err := (player.Fake{}).Act(context.Background(), v)
		if err != nil {
			t.Error(err)
			w.WriteHeader(400)
			return
		}
		if v.Phase == game.FollowUp {
			c.Text = ""
		}
		var roster []string
		for _, p := range input.Players {
			roster = append(roster, p.ID)
		}
		json.NewEncoder(w).Encode(map[string]any{"choices": []any{map[string]any{"message": map[string]any{"content": wireCommand(c, roster...)}, "finish_reason": "stop"}}, "echo": secret, "usage": map[string]int{"prompt_tokens": 100, "completion_tokens": 10, "total_tokens": 110}})
	}))
	defer server.Close()
	dir := t.TempDir()
	resource := filepath.Join(dir, "scenario.yaml")
	b, err := os.ReadFile(fixtureResource(t))
	if err != nil {
		t.Fatal(err)
	}
	var spec game.Scenario
	yaml.Unmarshal(b, &spec)
	chance := 1.0
	spec.Play.FollowUpProbability = &chance
	b, _ = yaml.Marshal(spec)
	if err = os.WriteFile(resource, b, 0600); err != nil {
		t.Fatal(err)
	}
	profile := filepath.Join(dir, "llm.yaml")
	settings := fmt.Sprintf("schema_version: 2\nprovider: localllm\nbase_url: %s/v1\napi_key_env: KATHA_DEBUG_TEST_KEY\nllm:\n  model: local-model\n  temperature: 0.8\n  max_tokens: 2048\n  timeout_seconds: 10\n  max_input_bytes: 48000\n  max_output_chars: 1200\n", server.URL)
	if err = os.WriteFile(profile, []byte(settings), 0600); err != nil {
		t.Fatal(err)
	}
	save := filepath.Join(dir, "game.json")
	logPath := filepath.Join(dir, "trace.jsonl")
	var out bytes.Buffer
	cloud := func() (llm.Client, error) {
		t.Error("debug used cloud provider")
		return nil, fmt.Errorf("cloud disabled")
	}
	args := []string{"new", "-scenario", resource, "-config", profile, "-human-seat", "0", "-seed", "1", "-save", save, "-debug-log", logPath, "-format-repair=false"}
	if err = runFastInternal(context.Background(), args, strings.NewReader("/quit\n"), &out, cloud); err != nil {
		t.Fatal(err, out.String())
	}
	cp, err := (storage.File{Path: save}).Load()
	if err != nil {
		t.Fatal(err)
	}
	if cp.State.Revision != 4 || calls != 5 {
		t.Fatal("debug changed API count or advanced failed turn", calls, cp.State.Revision)
	}
	logData, err := os.ReadFile(logPath)
	if err != nil {
		t.Fatal(err)
	}
	if bytes.Contains(logData, []byte(secret)) || bytes.Contains(logData, []byte("Authorization")) {
		t.Fatal("credentials leaked")
	}
	foundHTTP, foundFailure := false, false
	for _, line := range bytes.Split(bytes.TrimSpace(logData), []byte("\n")) {
		var entry struct {
			Event string          `json:"event"`
			Data  json.RawMessage `json:"data"`
		}
		if err = json.Unmarshal(line, &entry); err != nil {
			t.Fatal("invalid JSONL", err)
		}
		if entry.Event != "model" {
			continue
		}
		var event player.TraceEvent
		if err = json.Unmarshal(entry.Data, &event); err != nil {
			t.Fatal(err)
		}
		if event.Kind == "http" && event.HTTP.Stage == "response" {
			foundHTTP = strings.Contains(event.HTTP.Body, "finish_reason") && event.HTTP.Status == 200
		}
		if event.Kind == "validation" && event.Code == "empty_text" {
			foundFailure = true
		}
	}
	if !foundHTTP || !foundFailure {
		t.Fatal("missing HTTP body or validation error")
	}
	// Existing files are protected before any model call.
	if err = runFastInternal(context.Background(), []string{"resume", "-save", save, "-debug-log", logPath, "-format-repair=false"}, strings.NewReader(""), &out, cloud); err == nil {
		t.Fatal("existing log overwritten")
	}
	after, _ := os.ReadFile(logPath)
	if !bytes.Equal(after, logData) || calls != 5 {
		t.Fatal("existing file changed or API called")
	}
	next := filepath.Join(dir, "resume.jsonl")
	if err = runFastInternal(context.Background(), []string{"resume", "-save", save, "-debug-log", next, "-format-repair=false"}, strings.NewReader("/quit\n"), &out, cloud); err != nil {
		t.Fatal(err)
	}
	if calls != 6 {
		t.Fatal("resume debug made extra calls")
	}
}

func TestDebugCannotReplaceSave(t *testing.T) {
	path := filepath.Join(t.TempDir(), "game.json")
	var out bytes.Buffer
	err := Run(context.Background(), []string{"new", "-save", path, "-debug-log", path}, strings.NewReader(""), &out)
	if err == nil {
		t.Fatal("save/log collision accepted")
	}
	if _, err = os.Stat(path); !os.IsNotExist(err) {
		t.Fatal("collision created a file")
	}
}
