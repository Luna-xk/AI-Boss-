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
