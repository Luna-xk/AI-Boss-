package match_test

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"aijianli/internal/llm"
	"aijianli/internal/match"
	"aijianli/internal/model"
)

func TestLLMRankerParsesJSON(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, _ := json.Marshal(map[string]any{
			"choices": []map[string]any{
				{"message": map[string]any{
					"content": `{"score":88,"pros":["技能匹配","年限合适"],"risks":["行业略偏"]}`,
				}},
			},
		})
		_, _ = w.Write(body)
	}))
	t.Cleanup(srv.Close)

	r := match.LLMRanker{Client: &llm.Client{
		BaseURL:    srv.URL + "/v1",
		APIKey:     "k",
		Model:      "m",
		HTTPClient: srv.Client(),
	}}
	score, pros, risks, err := r.Rank(context.Background(), `{"skills":["Go"]}`, model.Job{
		Title: "Go 开发",
		JD:    "Go Kafka",
	})
	if err != nil {
		t.Fatal(err)
	}
	if score != 88 {
		t.Fatalf("score=%d, want 88", score)
	}
	if len(pros) != 2 || pros[0] != "技能匹配" {
		t.Fatalf("pros=%v", pros)
	}
	if len(risks) != 1 || risks[0] != "行业略偏" {
		t.Fatalf("risks=%v", risks)
	}
}

func TestLLMRankerNilClient(t *testing.T) {
	r := match.LLMRanker{}
	_, _, _, err := r.Rank(context.Background(), "s", model.Job{})
	if err == nil || !strings.Contains(err.Error(), "nil") {
		t.Fatalf("want nil client error, got %v", err)
	}
}
