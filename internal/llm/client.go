package llm

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"strings"
	"time"
)

const (
	envBase   = "AIJIANLI_LLM_BASE"
	envAPIKey = "AIJIANLI_LLM_API_KEY"
	envModel  = "AIJIANLI_LLM_MODEL"

	defaultBase  = "https://api.openai.com/v1"
	defaultModel = "gpt-4o-mini"
)

// Client talks to an OpenAI-compatible Chat Completions API.
type Client struct {
	BaseURL    string
	APIKey     string
	Model      string
	HTTPClient *http.Client
}

// NewFromEnv builds a Client from AIJIANLI_LLM_* environment variables.
func NewFromEnv() *Client {
	base := strings.TrimRight(os.Getenv(envBase), "/")
	if base == "" {
		base = defaultBase
	}
	model := os.Getenv(envModel)
	if model == "" {
		model = defaultModel
	}
	return &Client{
		BaseURL: base,
		APIKey:  os.Getenv(envAPIKey),
		Model:   model,
		HTTPClient: &http.Client{
			Timeout: 60 * time.Second,
		},
	}
}

// ChatCompletionsURL returns the full chat completions endpoint.
func (c *Client) ChatCompletionsURL() string {
	base := strings.TrimRight(c.BaseURL, "/")
	if base == "" {
		base = defaultBase
	}
	return base + "/chat/completions"
}

type chatRequest struct {
	Model          string        `json:"model"`
	Messages       []chatMessage `json:"messages"`
	ResponseFormat *respFormat   `json:"response_format,omitempty"`
}

type chatMessage struct {
	Role    string `json:"role"`
	Content string `json:"content"`
}

type respFormat struct {
	Type string `json:"type"`
}

type chatResponse struct {
	Choices []struct {
		Message struct {
			Content string `json:"content"`
		} `json:"message"`
	} `json:"choices"`
	Error *struct {
		Message string `json:"message"`
		Type    string `json:"type"`
	} `json:"error,omitempty"`
}

// ChatJSON posts a chat completion that must return JSON, then unmarshals into out.
func (c *Client) ChatJSON(ctx context.Context, system, user string, out any) error {
	if c == nil {
		return fmt.Errorf("llm: nil client")
	}
	if c.APIKey == "" {
		return fmt.Errorf("llm: missing API key (%s)", envAPIKey)
	}
	model := c.Model
	if model == "" {
		model = defaultModel
	}
	hc := c.HTTPClient
	if hc == nil {
		hc = http.DefaultClient
	}

	body, err := json.Marshal(chatRequest{
		Model: model,
		Messages: []chatMessage{
			{Role: "system", Content: system},
			{Role: "user", Content: user},
		},
		ResponseFormat: &respFormat{Type: "json_object"},
	})
	if err != nil {
		return fmt.Errorf("llm: marshal request: %w", err)
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.ChatCompletionsURL(), bytes.NewReader(body))
	if err != nil {
		return fmt.Errorf("llm: build request: %w", err)
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", "Bearer "+c.APIKey)

	resp, err := hc.Do(req)
	if err != nil {
		return fmt.Errorf("llm: request failed: %w", err)
	}
	defer resp.Body.Close()

	raw, err := io.ReadAll(resp.Body)
	if err != nil {
		return fmt.Errorf("llm: read response: %w", err)
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return fmt.Errorf("llm: HTTP %d: %s", resp.StatusCode, truncate(string(raw), 400))
	}

	var cr chatResponse
	if err := json.Unmarshal(raw, &cr); err != nil {
		return fmt.Errorf("llm: decode response: %w", err)
	}
	if cr.Error != nil && cr.Error.Message != "" {
		return fmt.Errorf("llm: api error: %s", cr.Error.Message)
	}
	if len(cr.Choices) == 0 {
		return fmt.Errorf("llm: empty choices")
	}
	content := strings.TrimSpace(cr.Choices[0].Message.Content)
	content = stripJSONFence(content)
	if err := json.Unmarshal([]byte(content), out); err != nil {
		return fmt.Errorf("llm: unmarshal content: %w", err)
	}
	return nil
}

func stripJSONFence(s string) string {
	s = strings.TrimSpace(s)
	if !strings.HasPrefix(s, "```") {
		return s
	}
	s = strings.TrimPrefix(s, "```")
	s = strings.TrimSpace(s)
	if strings.HasPrefix(strings.ToLower(s), "json") {
		s = strings.TrimSpace(s[4:])
	}
	if i := strings.LastIndex(s, "```"); i >= 0 {
		s = s[:i]
	}
	return strings.TrimSpace(s)
}

func truncate(s string, n int) string {
	if len(s) <= n {
		return s
	}
	return s[:n] + "..."
}
