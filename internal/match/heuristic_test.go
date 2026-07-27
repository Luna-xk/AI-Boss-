package match_test

import (
	"context"
	"testing"

	"aijianli/internal/match"
	"aijianli/internal/model"
)

func TestHeuristicRankerPrefersGoBackend(t *testing.T) {
	h := match.HeuristicRanker{}
	summary := `{"skills":["Go","区块链","后端"],"highlights":["高并发"]}`
	good, _, _, err := h.Rank(context.Background(), summary, model.Job{
		Title: "Golang 区块链后端",
		JD:    "负责 Go 链上服务",
	})
	if err != nil {
		t.Fatal(err)
	}
	bad, _, risks, err := h.Rank(context.Background(), summary, model.Job{
		Title: "医学数据实习",
		JD:    "实验室数据整理",
	})
	if err != nil {
		t.Fatal(err)
	}
	if good <= bad {
		t.Fatalf("good=%d bad=%d risks=%v", good, bad, risks)
	}
	if good < 70 {
		t.Fatalf("good score too low: %d", good)
	}
}
