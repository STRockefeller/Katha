package localllm_test

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"katha/internal/llm"
	"katha/internal/llm/localllm"
)

func TestLocalContractWithoutCloudFieldsOrCredentials(t *testing.T) {
	for _, key := range []string{"", "local-test-key"} {
		t.Run(key, func(t *testing.T) {
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if r.URL.Path != "/v1/chat/completions" || r.Method != "POST" {
					t.Error("wrong endpoint")
				}
				want := ""
				if key != "" {
					want = "Bearer " + key
				}
				if r.Header.Get("Authorization") != want {
					t.Error("wrong authorization")
				}
				var body map[string]any
				if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
					t.Error(err)
				}
				if body["model"] != "local-model" || body["stream"] != false || body["thinking"] != nil || body["reasoning_effort"] != nil {
					t.Error("provider-specific fields leaked")
				}
				if body["response_format"].(map[string]any)["type"] != "json_object" {
					t.Error("missing JSON mode")
				}
				fmt.Fprint(w, `{"choices":[{"message":{"content":"{\"action\":\"pass\"}"},"finish_reason":"stop"}],"usage":{"prompt_tokens":3,"completion_tokens":2,"total_tokens":5}}`)
			}))
			defer server.Close()
			client, err := localllm.New(server.URL+"/v1/", key, server.Client())
			if err != nil {
				t.Fatal(err)
			}
			cfg := llm.DefaultConfig()
			cfg.Model = "local-model"
			out, err := client.Generate(context.Background(), llm.Request{Config: cfg, Messages: []llm.Message{{Role: "user", Content: "JSON"}}})
			if err != nil {
				t.Fatal(err)
			}
			if out.Content != `{"action":"pass"}` || out.Usage.TotalTokens != 5 {
				t.Fatal("wrong response")
			}
		})
	}
}
func TestLocalFailuresAndCancellation(t *testing.T) {
	for _, tc := range []struct {
		status int
		body   string
	}{
		{404, `secret-body`}, {503, `secret-body`}, {200, `invalid-secret-body`}, {200, `{"choices":[{"message":{"content":"secret-body"},"finish_reason":"length"}]}`}, {200, `{"choices":[{"message":{"content":" "},"finish_reason":"stop"}]}`},
	} {
		server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { w.WriteHeader(tc.status); fmt.Fprint(w, tc.body) }))
		client, err := localllm.New(server.URL, "", nil)
		if err != nil {
			t.Fatal(err)
		}
		out, err := client.Generate(context.Background(), llm.Request{Config: llm.DefaultConfig()})
		server.Close()
		if err == nil || strings.Contains(err.Error(), "secret-body") || out.Content != "" {
			t.Fatal("invalid response accepted or body leaked", err)
		}
	}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		select {
		case <-r.Context().Done():
		case <-time.After(100 * time.Millisecond):
		}
	}))
	defer server.Close()
	c, err := localllm.New(server.URL, "", nil)
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Millisecond)
	defer cancel()
	if _, err = c.Generate(ctx, llm.Request{Config: llm.DefaultConfig()}); !errors.Is(err, context.DeadlineExceeded) {
		t.Fatal(err)
	}
	for _, base := range []string{"file:///tmp", "http://user:password@localhost/v1", "http://localhost/v1?key=secret", "http://localhost/v1/chat/completions"} {
		if _, err = localllm.New(base, "", nil); err == nil {
			t.Fatal("invalid URL accepted")
		}
	}
}
