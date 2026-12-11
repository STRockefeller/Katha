package localllm_test

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"katha/internal/llm"
	"katha/internal/llm/localllm"
)

func TestOptionalHTTPTraceIncludesRejectedBodyWithoutHeaders(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(503)
		w.Write([]byte(`{"error":"model loading"}`))
	}))
	defer server.Close()
	client, err := localllm.New(server.URL, "test-authorization-secret", server.Client())
	if err != nil {
		t.Fatal(err)
	}
	var events []llm.HTTPTrace
	ctx := llm.WithHTTPTrace(context.Background(), func(x llm.HTTPTrace) { events = append(events, x) })
	_, err = client.Generate(ctx, llm.Request{Config: llm.DefaultConfig(), Messages: []llm.Message{{Role: "user", Content: "hello"}}})
	if err == nil || len(events) != 2 {
		t.Fatal("missing rejected HTTP response")
	}
	if events[1].Status != 503 || !strings.Contains(events[1].Body, "model loading") {
		t.Fatal("missing error body")
	}
	if strings.Contains(events[0].Body, "test-authorization-secret") || strings.Contains(events[0].Body, "Authorization") {
		t.Fatal("headers captured")
	}
}
