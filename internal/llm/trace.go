package llm

import "context"

// HTTPTrace captures bodies only when a diagnostic consumer is present.
// Headers and endpoint URLs (which may contain credentials) are never captured.
type HTTPTrace struct {
	Provider  string `json:"provider"`
	Stage     string `json:"stage"`
	Status    int    `json:"status,omitempty"`
	Body      string `json:"body"`
	Truncated bool   `json:"truncated,omitempty"`
	ReadError string `json:"read_error,omitempty"`
}
type httpTraceKey struct{}

func WithHTTPTrace(ctx context.Context, sink func(HTTPTrace)) context.Context {
	return context.WithValue(ctx, httpTraceKey{}, sink)
}
func HasHTTPTrace(ctx context.Context) bool {
	f, _ := ctx.Value(httpTraceKey{}).(func(HTTPTrace))
	return f != nil
}
func TraceHTTP(ctx context.Context, provider, stage string, status int, body []byte, readErr error) {
	f, _ := ctx.Value(httpTraceKey{}).(func(HTTPTrace))
	if f == nil {
		return
	}
	e := HTTPTrace{Provider: provider, Stage: stage, Status: status}
	const limit = 2 << 20
	if len(body) > limit {
		body = body[:limit]
		e.Truncated = true
	}
	e.Body = string(body)
	if readErr != nil {
		e.ReadError = readErr.Error()
	}
	f(e)
}
