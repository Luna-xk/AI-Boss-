package main

import (
	"context"
	"fmt"
	"log"
	"net/http"
	"os"

	"aijianli/internal/api"
	"aijianli/internal/circuit"
	"aijianli/internal/llm"
	"aijianli/internal/match"
	"aijianli/internal/model"
	"aijianli/internal/resume"
	"aijianli/internal/store"
)

// fixedRanker is used when AIJIANLI_LLM_API_KEY is unset (local/dev).
type fixedRanker struct{ score int }

func (f fixedRanker) Rank(ctx context.Context, summary string, job model.Job) (int, []string, []string, error) {
	_ = ctx
	_ = summary
	_ = job
	return f.score, []string{"本地占位评分"}, []string{"未配置 LLM"}, nil
}

func main() {
	s, err := store.Open("data/app.db")
	if err != nil {
		log.Fatal(err)
	}
	defer s.Close()
	if err := s.Migrate(); err != nil {
		log.Fatal(err)
	}

	br := circuit.NewBreaker()
	client := llm.NewFromEnv()
	fakeLLM := os.Getenv("AIJIANLI_LLM_FAKE") == "1"
	var summarizer resume.Summarizer = resume.StaticSummarizer{}
	var ranker match.Ranker = match.HeuristicRanker{}
	if client.APIKey != "" && !fakeLLM {
		summarizer = resume.LLMSummarizer{Client: client}
		ranker = match.LLMRanker{Client: client}
		log.Println("LLM ranking enabled")
	} else if fakeLLM {
		ranker = fixedRanker{score: 80}
		log.Println("AIJIANLI_LLM_FAKE=1: static summarizer + fixed ranker (score 80)")
	} else {
		log.Println("AIJIANLI_LLM_API_KEY unset: heuristic ranker (settings + resume)")
	}

	pipe := &match.Pipeline{Store: s, Ranker: ranker}
	a := api.New(api.Deps{
		Store:      s,
		Pipeline:   pipe,
		Breaker:    br,
		Summarizer: summarizer,
	})

	mux := http.NewServeMux()
	a.Routes(mux)
	mux.Handle("/", http.FileServer(http.Dir("web")))

	addr := "127.0.0.1:8787"
	fmt.Println("listening on", addr)
	log.Fatal(http.ListenAndServe(addr, mux))
}
