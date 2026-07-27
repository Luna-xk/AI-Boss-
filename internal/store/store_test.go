package store_test

import (
	"path/filepath"
	"testing"
	"time"

	"aijianli/internal/model"
	"aijianli/internal/store"
)

func TestUpsertJobDedup(t *testing.T) {
	dir := t.TempDir()
	s, err := store.Open(filepath.Join(dir, "t.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	if err := s.Migrate(); err != nil {
		t.Fatal(err)
	}
	j := model.Job{PlatformID: "boss-1", Title: "Go", Company: "A", City: "北京", JD: "go"}
	_, inserted, err := s.UpsertJob(j)
	if err != nil || !inserted {
		t.Fatalf("first insert: inserted=%v err=%v", inserted, err)
	}
	_, inserted, err = s.UpsertJob(j)
	if err != nil || inserted {
		t.Fatalf("second should not insert: inserted=%v err=%v", inserted, err)
	}
}

// TestDailyReportDefaultUsesUTCDay documents that DailyReport("") buckets by UTC date,
// matching CountActionsToday and RFC3339Nano timestamps written by the store.
func TestDailyReportDefaultUsesUTCDay(t *testing.T) {
	dir := t.TempDir()
	s, err := store.Open(filepath.Join(dir, "t.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	if err := s.Migrate(); err != nil {
		t.Fatal(err)
	}

	utcDay := time.Now().UTC().Format("2006-01-02")
	job, _, err := s.UpsertJob(model.Job{
		PlatformID:  "boss-utc-day",
		Title:       "Go",
		Company:     "A",
		City:        "北京",
		JD:          "go",
		CollectedAt: time.Now().UTC(),
	})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.SaveMatch(model.MatchResult{
		JobID:      job.ID,
		RulePassed: true,
		Score:      80,
		Status:     model.StatusPendingConfirm,
		UpdatedAt:  time.Now().UTC(),
	}); err != nil {
		t.Fatal(err)
	}

	rep, err := s.DailyReport("")
	if err != nil {
		t.Fatal(err)
	}
	if rep.Date != utcDay {
		t.Fatalf("DailyReport(\"\") date=%q, want UTC day %q", rep.Date, utcDay)
	}
	if rep.Collected != 1 {
		t.Fatalf("Collected=%d, want 1 for UTC day %s", rep.Collected, utcDay)
	}
	if rep.PendingConfirm != 1 {
		t.Fatalf("PendingConfirm=%d, want 1 for UTC day %s", rep.PendingConfirm, utcDay)
	}
}

func TestSaveMatchUpsertsByJobID(t *testing.T) {
	dir := t.TempDir()
	s, err := store.Open(filepath.Join(dir, "t.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	if err := s.Migrate(); err != nil {
		t.Fatal(err)
	}

	job, _, err := s.UpsertJob(model.Job{
		PlatformID: "boss-upsert-match",
		Title:      "Go",
		Company:    "A",
		City:       "北京",
		JD:         "go",
	})
	if err != nil {
		t.Fatal(err)
	}

	first, err := s.SaveMatch(model.MatchResult{
		JobID:      job.ID,
		RulePassed: true,
		Score:      70,
		Status:     model.StatusPendingConfirm,
		Pros:       []string{"a"},
		Risks:      []string{},
	})
	if err != nil {
		t.Fatal(err)
	}
	if first.ID == 0 {
		t.Fatal("first id empty")
	}

	second, err := s.SaveMatch(model.MatchResult{
		JobID:      job.ID,
		RulePassed: true,
		Score:      90,
		Status:     model.StatusSkipped,
		Pros:       []string{"b"},
		Risks:      []string{"r"},
	})
	if err != nil {
		t.Fatal(err)
	}
	if second.ID != first.ID {
		t.Fatalf("second id=%d want same as first=%d (upsert by job_id)", second.ID, first.ID)
	}
	if second.Score != 90 || second.Status != model.StatusSkipped {
		t.Fatalf("second not updated: %+v", second)
	}

	pending, err := s.ListMatches(model.StatusPendingConfirm)
	if err != nil {
		t.Fatal(err)
	}
	if len(pending) != 0 {
		t.Fatalf("old pending row should be updated away, got %+v", pending)
	}
	skipped, err := s.ListMatches(model.StatusSkipped)
	if err != nil {
		t.Fatal(err)
	}
	if len(skipped) != 1 || skipped[0].ID != first.ID {
		t.Fatalf("want one skipped row id=%d, got %+v", first.ID, skipped)
	}
}

func TestCountGreetedTodayAndResetExecuting(t *testing.T) {
	dir := t.TempDir()
	s, err := store.Open(filepath.Join(dir, "t.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	if err := s.Migrate(); err != nil {
		t.Fatal(err)
	}

	job, _, err := s.UpsertJob(model.Job{PlatformID: "boss-greet-count", Title: "Go", Company: "A", City: "北京", JD: "go"})
	if err != nil {
		t.Fatal(err)
	}
	m, err := s.SaveMatch(model.MatchResult{
		JobID: job.ID, RulePassed: true, Score: 80, Status: model.StatusExecuting,
	})
	if err != nil {
		t.Fatal(err)
	}
	n, err := s.ResetExecutingToConfirmed()
	if err != nil || n != 1 {
		t.Fatalf("reset n=%d err=%v", n, err)
	}
	if _, err := s.UpdateMatchStatus([]int64{m.ID}, model.StatusConfirmed, model.StatusGreeted); err != nil {
		t.Fatal(err)
	}
	greeted, err := s.CountGreetedToday()
	if err != nil {
		t.Fatal(err)
	}
	if greeted != 1 {
		t.Fatalf("CountGreetedToday=%d want 1", greeted)
	}
}
