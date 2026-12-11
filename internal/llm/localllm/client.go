// Package localllm connects to llama-server's OpenAI-compatible chat API.
package localllm

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"

	"katha/internal/llm"
)

const DefaultBaseURL = "http://127.0.0.1:8080/v1"
const DefaultModel = "local-model"

func ValidateKeyEnv(name string) error {
	for i, c := range name {
		if (c >= 'A' && c <= 'Z') || (c >= 'a' && c <= 'z') || c == '_' || (i > 0 && c >= '0' && c <= '9') {
			continue
		}
		return fmt.Errorf("api_key_env 只能填環境變數名稱，不是金鑰內容")
	}
	return nil
}

func ValidateBaseURL(base string) error {
	u, err := url.Parse(base)
	if err != nil || u.Host == "" || (u.Scheme != "http" && u.Scheme != "https") || u.User != nil || u.RawQuery != "" || u.Fragment != "" {
		return fmt.Errorf("base_url 必須是無帳密、query 或 fragment 的 HTTP(S) API 根網址")
	}
	if strings.HasSuffix(strings.TrimRight(u.Path, "/"), "/chat/completions") {
		return fmt.Errorf("base_url 請填到 /v1，不要包含 /chat/completions")
	}
	return nil
}

type Client struct {
	endpoint, key string
	http          *http.Client
}

func New(base, key string, client *http.Client) (*Client, error) {
	if base == "" {
		base = DefaultBaseURL
	}
	if err := ValidateBaseURL(base); err != nil {
		return nil, err
	}
	if strings.ContainsAny(key, "\r\n") {
		return nil, fmt.Errorf("本機 API 金鑰格式無效")
	}
	if client == nil {
		transport := http.DefaultTransport.(*http.Transport).Clone()
		transport.Proxy = nil
		client = &http.Client{Transport: transport}
	}
	copy := *client
	copy.CheckRedirect = func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }
	return &Client{endpoint: strings.TrimRight(base, "/") + "/chat/completions", key: strings.TrimSpace(key), http: &copy}, nil
}
func (c *Client) Generate(ctx context.Context, r llm.Request) (result llm.Result, err error) {
	if err = r.Config.Validate(); err != nil {
		return result, err
	}
	start := time.Now()
	defer func() { result.Usage.DurationMS = time.Since(start).Milliseconds() }()
	ctx, cancel := context.WithTimeout(ctx, time.Duration(r.Config.TimeoutSeconds)*time.Second)
	defer cancel()
	body, err := json.Marshal(struct {
		Model          string            `json:"model"`
		Messages       []llm.Message     `json:"messages"`
		Temperature    float64           `json:"temperature"`
		MaxTokens      int               `json:"max_tokens"`
		Stream         bool              `json:"stream"`
		ResponseFormat map[string]string `json:"response_format"`
	}{r.Config.Model, r.Messages, r.Config.Temperature, r.Config.MaxTokens, false, map[string]string{"type": "json_object"}})
	if err != nil {
		return result, err
	}
	llm.TraceHTTP(ctx, "localllm", "request", 0, body, nil)
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.endpoint, bytes.NewReader(body))
	if err != nil {
		return result, fmt.Errorf("無法建立本機 LLM 請求")
	}
	req.Header.Set("Content-Type", "application/json")
	if c.key != "" {
		req.Header.Set("Authorization", "Bearer "+c.key)
	}
	response, err := c.http.Do(req)
	if err != nil {
		if ctx.Err() != nil {
			return result, fmt.Errorf("本機 LLM 呼叫中斷或逾時: %w", ctx.Err())
		}
		return result, fmt.Errorf("本機 LLM 連線失敗；請確認 llama-server 與 base_url，不會轉用雲端服務")
	}
	defer response.Body.Close()
	if response.StatusCode != 200 && llm.HasHTTPTrace(ctx) {
		debugBody, debugErr := io.ReadAll(io.LimitReader(response.Body, (2<<20)+1))
		llm.TraceHTTP(ctx, "localllm", "response", response.StatusCode, debugBody, debugErr)
	}
	if response.StatusCode != 200 {
		hint := "請檢查本機服務"
		switch response.StatusCode {
		case 400:
			hint = "請檢查模型別名、參數及 server 上下文大小"
		case 401, 403:
			hint = "請檢查本機 server 的 API 金鑰設定"
		case 404:
			hint = "請檢查 base_url /v1 與模型別名"
		case 503:
			hint = "模型可能尚未載入完成"
		}
		return result, fmt.Errorf("本機 LLM HTTP %d；%s", response.StatusCode, hint)
	}
	data, err := io.ReadAll(io.LimitReader(response.Body, (2<<20)+1))
	llm.TraceHTTP(ctx, "localllm", "response", response.StatusCode, data, err)
	if err != nil {
		return result, fmt.Errorf("本機 LLM 回應讀取失敗")
	}
	if len(data) > 2<<20 {
		return result, fmt.Errorf("本機 LLM 回應超過大小限制")
	}
	var payload struct {
		Choices []struct {
			Message struct {
				Content string `json:"content"`
				Refusal string `json:"refusal"`
			} `json:"message"`
			FinishReason string `json:"finish_reason"`
		} `json:"choices"`
		Usage struct {
			Prompt     int `json:"prompt_tokens"`
			Completion int `json:"completion_tokens"`
			Total      int `json:"total_tokens"`
		} `json:"usage"`
	}
	if json.Unmarshal(data, &payload) != nil {
		return result, fmt.Errorf("本機 LLM 未回傳有效的 Chat Completions JSON")
	}
	u := payload.Usage
	if u.Prompt < 0 || u.Completion < 0 || u.Total < 0 {
		return result, fmt.Errorf("本機 LLM 用量無效")
	}
	result.Usage.PromptTokens = u.Prompt
	result.Usage.CompletionTokens = u.Completion
	result.Usage.TotalTokens = u.Total
	if len(payload.Choices) != 1 {
		return result, fmt.Errorf("本機 LLM 未提供單一回答")
	}
	choice := payload.Choices[0]
	if choice.Message.Refusal != "" || choice.FinishReason == "content_filter" {
		return result, fmt.Errorf("本機 LLM 拒絕回答")
	}
	if choice.FinishReason != "stop" {
		return result, fmt.Errorf("本機 LLM 回答未完整結束，請檢查 max_tokens 或 server 上下文設定")
	}
	if strings.TrimSpace(choice.Message.Content) == "" {
		return result, fmt.Errorf("本機 LLM 回答為空")
	}
	result.Content = choice.Message.Content
	return result, nil
}
