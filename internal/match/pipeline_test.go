package match_test

import (
	"context"
	"errors"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"aijianli/internal/match"
	"aijianli/internal/model"
	"aijianli/internal/store"
)

type fakeRanker struct{ score int }

func (f fakeRanker) Rank(ctx context.Context, summary string, job model.Job) (int, []string, []string, error) {
	return f.score, []string{"技能匹配"}, []string{"行业略偏"}, nil
}

func openSeededStore(t *testing.T) *store.Store {
	t.Helper()
	dir := t.TempDir()
	s, err := store.Open(filepath.Join(dir, "t.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = s.Close() })
	if err := s.Migrate(); err != nil {
		t.Fatal(err)
	}
	_, err = s.UpsertConfig(model.SearchConfig{
		Cities:          []string{"北京"},
		Keywords:        []string{"Go"},
		SalaryMin:       20,
		SalaryMax:       40,
		MinScore:        70,
		DailyCollectMax: 50,
		DailyApplyMax:   20,
		DedupDays:       14,
	})
	if err != nil {
		t.Fatal(err)
	}
	_, err = s.UpsertProfile(model.Profile{
		Summary: `{"skills":["Go"],"years":5,"cities":["北京"]}`,
	})
	if err != nil {
		t.Fatal(err)
	}
	return s
}

func qualifyingJob(platformID string) model.Job {
	return model.Job{
		PlatformID: platformID,
		Title:      "Go 开发",
		Company:    "某科技",
		City:       "北京",
		SalaryMin:  25,
		SalaryMax:  35,
		JD:         "负责 Go 后端与 Kafka",
		URL:        "https://www.zhipin.com/job/" + platformID,
	}
}

func TestPipelineIngestPending(t *testing.T) {
	s := openSeededStore(t)
	p := &match.Pipeline{Store: s, Ranker: fakeRanker{score: 85}}

	got, err := p.Ingest(context.Background(), qualifyingJob("boss-pending-1"))
	if err != nil {
		t.Fatal(err)
	}
	if got.Status != model.StatusPendingConfirm {
		t.Fatalf("status=%s, want pending_confirm", got.Status)
	}
	if got.Score != 85 {
		t.Fatalf("score=%d, want 85", got.Score)
	}
	if !got.RulePassed {
		t.Fatal("RulePassed=false, want true")
	}
	if len(got.Pros) == 0 || len(got.Risks) == 0 {
		t.Fatalf("pros/risks empty: %+v", got)
	}

	listed, err := s.ListMatches(model.StatusPendingConfirm)
	if err != nil {
		t.Fatal(err)
	}
	if len(listed) != 1 {
		t.Fatalf("pending list len=%d, want 1", len(listed))
	}
}

func TestPipelineIngestRuleReject(t *testing.T) {
	s := openSeededStore(t)
	p := &match.Pipeline{Store: s, Ranker: fakeRanker{score: 85}}

	job := qualifyingJob("boss-rule-1")
	job.City = "上海" // not in config cities
	got, err := p.Ingest(context.Background(), job)
	if err != nil {
		t.Fatal(err)
	}
	if got.Status != model.StatusSkipped {
		t.Fatalf("status=%s, want skipped", got.Status)
	}
	if got.RulePassed {
		t.Fatal("RulePassed=true, want false")
	}
	if got.RuleFailReason != "city" {
		t.Fatalf("reason=%q, want city", got.RuleFailReason)
	}
}

func TestPipelineIngestLowScore(t *testing.T) {
	s := openSeededStore(t)
	p := &match.Pipeline{Store: s, Ranker: fakeRanker{score: 50}}

	got, err := p.Ingest(context.Background(), qualifyingJob("boss-low-1"))
	if err != nil {
		t.Fatal(err)
	}
	if got.Status != model.StatusSkipped {
		t.Fatalf("status=%s, want skipped", got.Status)
	}
	if !got.RulePassed {
		t.Fatal("RulePassed=false, want true")
	}
	if got.Score != 50 {
		t.Fatalf("score=%d, want 50", got.Score)
	}
}

func TestPipelineIngestDedup(t *testing.T) {
	s := openSeededStore(t)
	p := &match.Pipeline{Store: s, Ranker: fakeRanker{score: 85}}

	first, err := p.Ingest(context.Background(), qualifyingJob("boss-dedup-1"))
	if err != nil {
		t.Fatal(err)
	}
	if first.Status != model.StatusPendingConfirm {
		t.Fatalf("first status=%s", first.Status)
	}

	second, err := p.Ingest(context.Background(), qualifyingJob("boss-dedup-1"))
	if err != nil {
		t.Fatal(err)
	}
	// Still pending — return existing row instead of fake skipped, so UI pending count stays correct.
	if second.Status != model.StatusPendingConfirm {
		t.Fatalf("second status=%s, want pending_confirm (existing)", second.Status)
	}

	listed, err := s.ListMatches(model.StatusPendingConfirm)
	if err != nil {
		t.Fatal(err)
	}
	if len(listed) != 1 {
		t.Fatalf("pending list len=%d after dedup, want 1", len(listed))
	}
}

func TestPipelineIngestCollectLimit(t *testing.T) {
	s := openSeededStore(t)
	_, err := s.UpsertConfig(model.SearchConfig{
		Cities:          []string{"北京"},
		Keywords:        []string{"Go"},
		SalaryMin:       20,
		SalaryMax:       40,
		MinScore:        70,
		DailyCollectMax: 1,
		DedupDays:       14,
	})
	if err != nil {
		t.Fatal(err)
	}
	p := &match.Pipeline{Store: s, Ranker: fakeRanker{score: 85}}

	if _, err := p.Ingest(context.Background(), qualifyingJob("boss-limit-1")); err != nil {
		t.Fatal(err)
	}
	_, err = p.Ingest(context.Background(), qualifyingJob("boss-limit-2"))
	if err == nil || !errors.Is(err, match.ErrCollectLimit) {
		t.Fatalf("want ErrCollectLimit, got %v", err)
	}
	if err != nil && !strings.Contains(err.Error(), "collect_limit") {
		t.Fatalf("error should mention collect_limit: %v", err)
	}
}

func TestPipelineIngestDedupWindow(t *testing.T) {
	s := openSeededStore(t)
	// Seed an old skipped match outside DedupDays window via direct store writes.
	job, _, err := s.UpsertJob(model.Job{
		PlatformID:  "boss-old-1",
		Title:       "Go 开发",
		Company:     "旧公司",
		City:        "北京",
		SalaryMin:   25,
		SalaryMax:   35,
		JD:          "Go",
		CollectedAt: time.Now().UTC().Add(-30 * 24 * time.Hour),
	})
	if err != nil {
		t.Fatal(err)
	}
	_, err = s.SaveMatch(model.MatchResult{
		JobID:      job.ID,
		RulePassed: false,
		Status:     model.StatusSkipped,
		UpdatedAt:  time.Now().UTC().Add(-30 * 24 * time.Hour),
	})
	if err != nil {
		t.Fatal(err)
	}

	p := &match.Pipeline{Store: s, Ranker: fakeRanker{score: 90}}
	got, err := p.Ingest(context.Background(), qualifyingJob("boss-old-1"))
	if err != nil {
		t.Fatal(err)
	}
	if got.Status != model.StatusPendingConfirm {
		t.Fatalf("status=%s, want pending_confirm after window expired", got.Status)
	}
}
