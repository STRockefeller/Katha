package deepseek_test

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
	"katha/internal/llm/deepseek"
)

func request() llm.Request {
	return llm.Request{Config: llm.DefaultConfig(), Messages: []llm.Message{{Role: "system", Content: "Return JSON"}, {Role: "user", Content: "story"}}}
}
func TestChatCompletionContract(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != "POST" || r.URL.Path != "/chat/completions" || r.Header.Get("Authorization") != "Bearer test-secret" {
			t.Error("request authentication/path mismatch")
		}
		var payload map[string]any
		if err := json.NewDecoder(r.Body).Decode(&payload); err != nil {
			t.Error(err)
		}
		if payload["model"] != request().Config.Model || payload["stream"] != false {
			t.Error("model/stream mismatch")
		}
		if payload["response_format"].(map[string]any)["type"] != "json_object" || payload["thinking"].(map[string]any)["type"] != "disabled" {
			t.Error("mode mismatch")
		}
		fmt.Fprint(w, `{"choices":[{"message":{"content":"{\"action\":\"pass\"}","reasoning_content":"must not be exposed"},"finish_reason":"stop"}],"usage":{"prompt_tokens":12,"completion_tokens":3,"total_tokens":15}}`)
	}))
	defer server.Close()
	client, err := deepseek.New("test-secret", server.URL+"/chat/completions", server.Client())
	if err != nil {
		t.Fatal(err)
	}
	result, err := client.Generate(context.Background(), request())
	if err != nil {
		t.Fatal(err)
	}
	if result.Content != `{"action":"pass"}` || result.Usage.TotalTokens != 15 || result.Usage.PromptTokens != 12 || result.Usage.DurationMS < 0 {
		t.Fatal(result)
	}
}

func TestFailuresAreBoundedAndSanitized(t *testing.T) {
	for _, tc := range []struct {
		name   string
		status int
		body   string
	}{
		{"auth", 401, `{"message":"test-secret"}`},
		{"rate limit", 429, `test-secret`},
		{"server", 503, `test-secret`},
		{"invalid JSON", 200, `test-secret`},
		{"missing choices", 200, `{}`},
		{"empty", 200, `{"choices":[{"message":{"content":" "},"finish_reason":"stop"}]}`},
		{"truncated", 200, `{"choices":[{"message":{"content":"test-secret"},"finish_reason":"length"}]}`},
		{"refused", 200, `{"choices":[{"message":{"refusal":"test-secret"},"finish_reason":"stop"}]}`},
		{"filtered", 200, `{"choices":[{"message":{"content":"test-secret"},"finish_reason":"content_filter"}]}`},
		{"negative usage", 200, `{"choices":[{"message":{"content":"test-secret"},"finish_reason":"stop"}],"usage":{"prompt_tokens":-1}}`},
		{"oversized", 200, strings.Repeat("x", (2<<20)+1)},
	} {
		t.Run(tc.name, func(t *testing.T) {
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { w.WriteHeader(tc.status); fmt.Fprint(w, tc.body) }))
			defer server.Close()
			c, err := deepseek.New("test-secret", server.URL, nil)
			if err != nil {
				t.Fatal(err)
			}
			result, err := c.Generate(context.Background(), request())
			if err == nil {
				t.Fatal("expected failure")
			}
			if strings.Contains(err.Error(), "test-secret") || result.Content != "" {
				t.Fatal("provider content or credential leaked")
			}
		})
	}
}
func TestCancellationAndNoRedirect(t *testing.T) {
	called := false
	target := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { called = true }))
	defer target.Close()
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, target.URL, http.StatusTemporaryRedirect)
	}))
	defer server.Close()
	c, err := deepseek.New("test-secret", server.URL, nil)
	if err != nil {
		t.Fatal(err)
	}
	if _, err = c.Generate(context.Background(), request()); err == nil || called {
		t.Fatal("followed redirect")
	}
	slow := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		select {
		case <-r.Context().Done():
		case <-time.After(100 * time.Millisecond):
		}
	}))
	defer slow.Close()
	c, err = deepseek.New("test-secret", slow.URL, nil)
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Millisecond)
	defer cancel()
	if _, err = c.Generate(ctx, request()); !errors.Is(err, context.DeadlineExceeded) {
		t.Fatal("deadline not preserved", err)
	}
	if _, err = deepseek.New("", deepseek.Endpoint, nil); err == nil {
		t.Fatal("empty key accepted")
	}
}
