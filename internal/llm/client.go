// Package llm talks to OpenAI-compatible chat APIs: DeepSeek in the cloud
// and Ollama locally. It supports tool (function) calling.
package llm

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"
)

type Message struct {
	Role       string     `json:"role"`
	Content    string     `json:"content"`
	ToolCalls  []ToolCall `json:"tool_calls,omitempty"`
	ToolCallID string     `json:"tool_call_id,omitempty"`
	Name       string     `json:"name,omitempty"`
	// Reasoning models may return their reasoning separately. It is sent
	// back only alongside tool calls (some APIs require that mid-loop).
	Reasoning string `json:"reasoning_content,omitempty"`
}

type ToolCall struct {
	ID       string `json:"id"`
	Type     string `json:"type"`
	Function struct {
		Name      string `json:"name"`
		Arguments string `json:"arguments"`
	} `json:"function"`
}

type Tool struct {
	Type     string       `json:"type"`
	Function ToolFunction `json:"function"`
}

type ToolFunction struct {
	Name        string         `json:"name"`
	Description string         `json:"description"`
	Parameters  map[string]any `json:"parameters"`
}

type Usage struct {
	PromptTokens     int `json:"prompt_tokens"`
	CompletionTokens int `json:"completion_tokens"`
	TotalTokens      int `json:"total_tokens"`
}

// Endpoint is one model at one API.
type Endpoint struct {
	Label   string // "fast", "strong", "local"
	BaseURL string // e.g. https://api.deepseek.com or http://127.0.0.1:11434
	Model   string
	APIKey  string
	Timeout time.Duration
}

func (e Endpoint) Ready() bool { return e.BaseURL != "" && e.Model != "" }

func (e Endpoint) url() string {
	b := strings.TrimRight(e.BaseURL, "/")
	if strings.HasSuffix(b, "/v1") {
		return b + "/chat/completions"
	}
	if strings.Contains(b, "11434") || strings.Contains(b, "ollama") {
		return b + "/v1/chat/completions"
	}
	return b + "/chat/completions"
}

type chatReq struct {
	Model       string    `json:"model"`
	Messages    []Message `json:"messages"`
	Tools       []Tool    `json:"tools,omitempty"`
	Temperature float64   `json:"temperature"`
	MaxTokens   int       `json:"max_tokens,omitempty"`
	Stream      bool      `json:"stream"`
}

type chatResp struct {
	Choices []struct {
		Message      Message `json:"message"`
		FinishReason string  `json:"finish_reason"`
	} `json:"choices"`
	Usage Usage `json:"usage"`
	Error *struct {
		Message string `json:"message"`
	} `json:"error"`
}

// Chat sends one completion request.
func (e Endpoint) Chat(ctx context.Context, msgs []Message, tools []Tool) (Message, Usage, error) {
	clean := make([]Message, len(msgs))
	for i, m := range msgs {
		if len(m.ToolCalls) == 0 {
			m.Reasoning = "" // only needed while a tool-call loop is in progress
		}
		clean[i] = m
	}
	body, _ := json.Marshal(chatReq{Model: e.Model, Messages: clean, Tools: tools, Temperature: 0.2, MaxTokens: 4096})
	timeout := e.Timeout
	if timeout == 0 {
		timeout = 2 * time.Minute
	}
	ctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	var lastErr error
	for attempt := 0; attempt < 3; attempt++ {
		if attempt > 0 {
			select {
			case <-time.After(time.Duration(attempt*attempt) * 2 * time.Second):
			case <-ctx.Done():
				return Message{}, Usage{}, ctx.Err()
			}
		}
		req, _ := http.NewRequestWithContext(ctx, "POST", e.url(), bytes.NewReader(body))
		req.Header.Set("Content-Type", "application/json")
		if e.APIKey != "" {
			req.Header.Set("Authorization", "Bearer "+e.APIKey)
		}
		res, err := http.DefaultClient.Do(req)
		if err != nil {
			lastErr = err
			continue
		}
		raw, _ := io.ReadAll(io.LimitReader(res.Body, 8<<20))
		res.Body.Close()
		if res.StatusCode == 429 || res.StatusCode >= 500 {
			lastErr = fmt.Errorf("%s: HTTP %d", e.Label, res.StatusCode)
			continue
		}
		var cr chatResp
		if err := json.Unmarshal(raw, &cr); err != nil {
			return Message{}, Usage{}, fmt.Errorf("%s: bad response (HTTP %d): %.200s", e.Label, res.StatusCode, raw)
		}
		if cr.Error != nil {
			return Message{}, Usage{}, fmt.Errorf("%s: %s", e.Label, cr.Error.Message)
		}
		if res.StatusCode != 200 || len(cr.Choices) == 0 {
			return Message{}, Usage{}, fmt.Errorf("%s: HTTP %d: %.200s", e.Label, res.StatusCode, raw)
		}
		return cr.Choices[0].Message, cr.Usage, nil
	}
	return Message{}, Usage{}, lastErr
}

// Embed calls Ollama's embedding endpoint.
func Embed(ctx context.Context, baseURL, model string, inputs []string) ([][]float32, error) {
	body, _ := json.Marshal(map[string]any{"model": model, "input": inputs})
	req, _ := http.NewRequestWithContext(ctx, "POST", strings.TrimRight(baseURL, "/")+"/api/embed", bytes.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		return nil, err
	}
	defer res.Body.Close()
	var out struct {
		Embeddings [][]float32 `json:"embeddings"`
		Error      string      `json:"error"`
	}
	if err := json.NewDecoder(res.Body).Decode(&out); err != nil {
		return nil, err
	}
	if out.Error != "" {
		return nil, fmt.Errorf("ollama: %s", out.Error)
	}
	if len(out.Embeddings) != len(inputs) {
		return nil, fmt.Errorf("ollama returned %d embeddings for %d inputs", len(out.Embeddings), len(inputs))
	}
	return out.Embeddings, nil
}

// OllamaUp reports whether a local Ollama server answers.
func OllamaUp(baseURL string) bool {
	c := http.Client{Timeout: 2 * time.Second}
	res, err := c.Get(strings.TrimRight(baseURL, "/") + "/api/tags")
	if err != nil {
		return false
	}
	res.Body.Close()
	return res.StatusCode == 200
}
