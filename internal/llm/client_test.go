package llm_test

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"aijianli/internal/llm"
)

func TestChatCompletionsURLDefaultAndJoin(t *testing.T) {
	c := &llm.Client{}
	if got := c.ChatCompletionsURL(); got != "https://api.openai.com/v1/chat/completions" {
		t.Fatalf("default URL: %s", got)
	}
	c.BaseURL = "https://example.com/v1/"
	if got := c.ChatCompletionsURL(); got != "https://example.com/v1/chat/completions" {
		t.Fatalf("joined URL: %s", got)
	}
}

func TestNewFromEnvDefaults(t *testing.T) {
	t.Setenv("AIJIANLI_LLM_BASE", "")
	t.Setenv("AIJIANLI_LLM_API_KEY", "")
	t.Setenv("AIJIANLI_LLM_MODEL", "")
	c := llm.NewFromEnv()
	if c.BaseURL != "https://api.openai.com/v1" {
		t.Fatalf("base=%q", c.BaseURL)
	}
	if c.Model != "gpt-4o-mini" {
		t.Fatalf("model=%q", c.Model)
	}
}

func TestChatJSONMissingKey(t *testing.T) {
	c := &llm.Client{BaseURL: "http://127.0.0.1:1", Model: "m"}
	err := c.ChatJSON(context.Background(), "sys", "user", &map[string]any{})
	if err == nil || !strings.Contains(err.Error(), "AIJIANLI_LLM_API_KEY") {
		t.Fatalf("want missing key error, got %v", err)
	}
}

func TestChatJSONHTTPErrorWrapped(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusBadRequest)
		_, _ = w.Write([]byte(`{"error":{"message":"bad req"}}`))
	}))
	t.Cleanup(srv.Close)

	c := &llm.Client{
		BaseURL:    srv.URL + "/v1",
		APIKey:     "k",
		Model:      "m",
		HTTPClient: srv.Client(),
	}
	err := c.ChatJSON(context.Background(), "sys", "user", &map[string]any{})
	if err == nil || !strings.Contains(err.Error(), "HTTP 400") {
		t.Fatalf("want HTTP wrap, got %v", err)
	}
}

func TestChatJSONSuccess(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/v1/chat/completions" {
			t.Errorf("path=%s", r.URL.Path)
		}
		if got := r.Header.Get("Authorization"); got != "Bearer secret" {
			t.Errorf("auth=%s", got)
		}
		body, _ := io.ReadAll(r.Body)
		var req map[string]any
		if err := json.Unmarshal(body, &req); err != nil {
			t.Fatal(err)
		}
		if req["model"] != "gpt-test" {
			t.Errorf("model=%v", req["model"])
		}
		_ = json.NewEncoder(w).Encode(map[string]any{
			"choices": []map[string]any{
				{"message": map[string]any{"content": `{"skills":["Go"],"years":3,"cities":["北京"],"salary_expect":"20-30K","highlights":["x"]}`}},
			},
		})
	}))
	t.Cleanup(srv.Close)

	c := &llm.Client{
		BaseURL:    srv.URL + "/v1",
		APIKey:     "secret",
		Model:      "gpt-test",
		HTTPClient: srv.Client(),
	}
	var out map[string]any
	if err := c.ChatJSON(context.Background(), "sys", "user", &out); err != nil {
		t.Fatal(err)
	}
	if out["skills"] == nil {
		t.Fatalf("out=%v", out)
	}
}

func TestChatJSONRequestFailureWrapped(t *testing.T) {
	c := &llm.Client{
		BaseURL: "http://127.0.0.1:1",
		APIKey:  "k",
		Model:   "m",
		HTTPClient: &http.Client{
			Transport: roundTripFunc(func(*http.Request) (*http.Response, error) {
				return nil, context.DeadlineExceeded
			}),
		},
	}
	err := c.ChatJSON(context.Background(), "sys", "user", &map[string]any{})
	if err == nil || !strings.Contains(err.Error(), "request failed") {
		t.Fatalf("want request failed wrap, got %v", err)
	}
}

type roundTripFunc func(*http.Request) (*http.Response, error)

func (f roundTripFunc) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }
