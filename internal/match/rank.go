package match

import (
	"context"
	"fmt"
	"strings"

	"aijianli/internal/llm"
	"aijianli/internal/model"
)

// Ranker scores a job against a resume summary.
type Ranker interface {
	Rank(ctx context.Context, summary string, job model.Job) (score int, pros, risks []string, err error)
}

// LLMRanker uses an OpenAI-compatible chat client for JSON ranking.
type LLMRanker struct {
	Client *llm.Client
}

type rankOut struct {
	Score int      `json:"score"`
	Pros  []string `json:"pros"`
	Risks []string `json:"risks"`
}

const rankSystem = `You are a job-match scorer. Reply with ONLY a JSON object (no markdown) exactly shaped as:
{"score":0-100,"pros":[],"risks":[]}
score is an integer 0-100. pros: up to 3 short match points. risks: 1-2 short risk points.`

func (r LLMRanker) Rank(ctx context.Context, summary string, job model.Job) (int, []string, []string, error) {
	if r.Client == nil {
		return 0, nil, nil, fmt.Errorf("llm ranker: nil client")
	}
	user := strings.Builder{}
	user.WriteString("Resume summary:\n")
	user.WriteString(summary)
	user.WriteString("\n\nJob title: ")
	user.WriteString(job.Title)
	user.WriteString("\nCompany: ")
	user.WriteString(job.Company)
	user.WriteString("\nCity: ")
	user.WriteString(job.City)
	user.WriteString("\nSalary: ")
	user.WriteString(job.SalaryText)
	user.WriteString("\nJD:\n")
	user.WriteString(job.JD)

	var out rankOut
	if err := r.Client.ChatJSON(ctx, rankSystem, user.String(), &out); err != nil {
		return 0, nil, nil, err
	}
	if out.Pros == nil {
		out.Pros = []string{}
	}
	if out.Risks == nil {
		out.Risks = []string{}
	}
	if out.Score < 0 {
		out.Score = 0
	}
	if out.Score > 100 {
		out.Score = 100
	}
	return out.Score, out.Pros, out.Risks, nil
}
