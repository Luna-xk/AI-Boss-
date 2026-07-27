package store_test

import (
	"path/filepath"
	"testing"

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
