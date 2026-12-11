// Package deepseek implements the DeepSeek Chat Completions API.
package deepseek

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

const Endpoint = "https://api.deepseek.com/chat/completions"

type Client struct {
	key, endpoint string
	http          *http.Client
}

// New accepts an alternate endpoint/client for local integration tests. The
// CLI always uses Endpoint and never persists credentials or endpoint overrides.
func New(key, endpoint string, client *http.Client) (*Client, error) {
	key = strings.TrimSpace(key)
	if key == "" || strings.ContainsAny(key, "\r\n") {
		return nil, fmt.Errorf("請設定有效的 DEEPSEEK_API_KEY 環境變數")
	}
	u, err := url.Parse(endpoint)
	if err != nil || u.Host == "" || (u.Scheme != "https" && u.Scheme != "http") || u.User != nil || u.RawQuery != "" {
		return nil, fmt.Errorf("invalid DeepSeek endpoint")
	}
	if client == nil {
		client = &http.Client{}
	}
	copy := *client
	copy.CheckRedirect = func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }
	return &Client{key: key, endpoint: endpoint, http: &copy}, nil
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
		ResponseFormat map[string]string `json:"response_format"`
		Thinking       map[string]string `json:"thinking"`
		Stream         bool              `json:"stream"`
	}{r.Config.Model, r.Messages, r.Config.Temperature, r.Config.MaxTokens, map[string]string{"type": "json_object"}, map[string]string{"type": "disabled"}, false})
	if err != nil {
		return result, err
	}
	llm.TraceHTTP(ctx, "deepseek", "request", 0, body, nil)
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.endpoint, bytes.NewReader(body))
	if err != nil {
		return result, fmt.Errorf("cannot create DeepSeek request")
	}
	req.Header.Set("Authorization", "Bearer "+c.key)
	req.Header.Set("Content-Type", "application/json")
	response, err := c.http.Do(req)
	if err != nil {
		if ctx.Err() != nil {
			return result, fmt.Errorf("DeepSeek 呼叫已中斷或逾時: %w", ctx.Err())
		}
		return result, fmt.Errorf("DeepSeek 連線失敗；請檢查網路後重試")
	}
	defer response.Body.Close()
	if response.StatusCode != 200 && llm.HasHTTPTrace(ctx) {
		debugBody, debugErr := io.ReadAll(io.LimitReader(response.Body, (2<<20)+1))
		llm.TraceHTTP(ctx, "deepseek", "response", response.StatusCode, debugBody, debugErr)
	}
	if response.StatusCode != http.StatusOK {
		hint := "請檢查設定或稍後重試"
		switch response.StatusCode {
		case 400:
			hint = "請檢查模型、參數或上下文長度"
		case 401, 403:
			hint = "請檢查 API 金鑰與權限"
		case 402:
			hint = "請檢查 API 帳戶餘額"
		case 429:
			hint = "請稍後再重試"
		}
		// Provider bodies can echo secrets or prompt text; never display them.
		return result, fmt.Errorf("DeepSeek HTTP %d；%s", response.StatusCode, hint)
	}
	data, err := io.ReadAll(io.LimitReader(response.Body, (2<<20)+1))
	llm.TraceHTTP(ctx, "deepseek", "response", response.StatusCode, data, err)
	if err != nil {
		return result, fmt.Errorf("DeepSeek 回應讀取失敗")
	}
	if len(data) > 2<<20 {
		return result, fmt.Errorf("DeepSeek 回應超過大小限制")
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
		return result, fmt.Errorf("DeepSeek 回應不是有效的 API JSON")
	}
	u := payload.Usage
	if u.Prompt < 0 || u.Completion < 0 || u.Total < 0 {
		return result, fmt.Errorf("DeepSeek 回應的用量無效")
	}
	result.Usage.PromptTokens = u.Prompt
	result.Usage.CompletionTokens = u.Completion
	result.Usage.TotalTokens = u.Total
	if len(payload.Choices) != 1 {
		return result, fmt.Errorf("DeepSeek 未提供單一回答")
	}
	choice := payload.Choices[0]
	if choice.Message.Refusal != "" || choice.FinishReason == "content_filter" {
		return result, fmt.Errorf("DeepSeek 拒絕回答；目前回合保持不變")
	}
	if choice.FinishReason != "stop" {
		return result, fmt.Errorf("DeepSeek 回答未完整結束；請檢查生成長度或重試")
	}
	if strings.TrimSpace(choice.Message.Content) == "" {
		return result, fmt.Errorf("DeepSeek 回答為空")
	}
	result.Content = choice.Message.Content
	return result, nil
}
