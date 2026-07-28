package match

import (
	"context"
	"errors"
	"fmt"
	"time"

	"aijianli/internal/model"
	"aijianli/internal/store"
)

// ErrCollectLimit is returned when today's collected jobs exceed DailyCollectMax.
var ErrCollectLimit = errors.New("collect_limit")

// Pipeline runs rule filter + ranking and persists MatchResult.
type Pipeline struct {
	Store  *store.Store
	Ranker Ranker
}

var dedupStatuses = []model.JobStatus{
	model.StatusPendingConfirm,
	model.StatusConfirmed,
	model.StatusExecuting,
	model.StatusGreeted,
	model.StatusFailed,
	model.StatusSkipped,
}

// Ingest upserts a job, applies RuleFilter + Rank, and saves a MatchResult.
func (p *Pipeline) Ingest(ctx context.Context, job model.Job) (model.MatchResult, error) {
	if p == nil || p.Store == nil {
		return model.MatchResult{}, fmt.Errorf("pipeline: nil store")
	}
	if p.Ranker == nil {
		return model.MatchResult{}, fmt.Errorf("pipeline: nil ranker")
	}

	cfg, err := p.Store.GetConfig()
	if err != nil {
		return model.MatchResult{}, err
	}

	// 1. Dedup within DedupDays for terminal / in-flight statuses.
	// Previously-skipped rows are re-evaluated (settings may have loosened).
	if existing, ok, err := p.findRecentDedup(job.PlatformID, cfg.DedupDays); err != nil {
		return model.MatchResult{}, err
	} else if ok {
		switch existing.Status {
		case model.StatusPendingConfirm, model.StatusConfirmed, model.StatusExecuting:
			_ = p.Store.AddLog(model.ActionLog{
				JobID:     existing.JobID,
				Action:    "dedup_skip",
				OK:        true,
				ErrorCode: "dedup",
				Message:   fmt.Sprintf("platform_id=%s status=%s", job.PlatformID, existing.Status),
			})
			return existing, nil
		case model.StatusGreeted, model.StatusFailed:
			_ = p.Store.AddLog(model.ActionLog{
				JobID:     existing.JobID,
				Action:    "dedup_skip",
				OK:        true,
				ErrorCode: "dedup",
				Message:   fmt.Sprintf("platform_id=%s status=%s", job.PlatformID, existing.Status),
			})
			return model.MatchResult{
				JobID:      existing.JobID,
				RulePassed: existing.RulePassed,
				Score:      existing.Score,
				Pros:       existing.Pros,
				Risks:      existing.Risks,
				Status:     model.StatusSkipped,
				UpdatedAt:  time.Now().UTC(),
				Job:        existing.Job,
			}, nil
		case model.StatusSkipped:
			// Fall through and re-run RuleFilter + Rank with current config.
		default:
			return existing, nil
		}
	}

	// Collect limit: block new platform IDs when today already at/over DailyCollectMax.
	existingJob, err := p.Store.GetJobByPlatformID(job.PlatformID)
	isNew := errors.Is(err, store.ErrNotFound)
	if err != nil && !isNew {
		return model.MatchResult{}, err
	}
	if isNew {
		rep, err := p.Store.DailyReport("")
		if err != nil {
			return model.MatchResult{}, err
		}
		if cfg.DailyCollectMax > 0 && rep.Collected >= cfg.DailyCollectMax {
			return model.MatchResult{}, ErrCollectLimit
		}
	} else {
		_ = existingJob // known job; re-ingest allowed if outside dedup window
	}

	// 2. UpsertJob
	saved, _, err := p.Store.UpsertJob(job)
	if err != nil {
		return model.MatchResult{}, err
	}
	_ = p.Store.AddLog(model.ActionLog{
		JobID:  saved.ID,
		Action: "collect",
		OK:     true,
	})

	// 3. RuleFilter
	passed, reason := RuleFilter(saved, cfg)
	if !passed {
		m, err := p.Store.SaveMatch(model.MatchResult{
			JobID:          saved.ID,
			RulePassed:     false,
			RuleFailReason: reason,
			Status:         model.StatusSkipped,
			Pros:           []string{},
			Risks:          []string{},
		})
		if err != nil {
			return model.MatchResult{}, err
		}
		_ = p.Store.AddLog(model.ActionLog{
			JobID:     saved.ID,
			Action:    "rule_reject",
			OK:        true,
			ErrorCode: reason,
			Message:   reason,
		})
		m.Job = &saved
		return m, nil
	}

	// 4. Rank
	profile, err := p.Store.GetProfile()
	summary := ""
	if err == nil {
		summary = profile.Summary
	} else if !errors.Is(err, store.ErrNotFound) {
		return model.MatchResult{}, err
	}

	score, pros, risks, err := p.Ranker.Rank(ctx, summary, saved)
	if err != nil {
		return model.MatchResult{}, err
	}
	if pros == nil {
		pros = []string{}
	}
	if risks == nil {
		risks = []string{}
	}

	status := model.StatusPendingConfirm
	if score < cfg.MinScore {
		status = model.StatusSkipped
	}

	m, err := p.Store.SaveMatch(model.MatchResult{
		JobID:      saved.ID,
		RulePassed: true,
		Score:      score,
		Pros:       pros,
		Risks:      risks,
		Status:     status,
	})
	if err != nil {
		return model.MatchResult{}, err
	}
	if status == model.StatusSkipped {
		_ = p.Store.AddLog(model.ActionLog{
			JobID:     saved.ID,
			Action:    "score_reject",
			OK:        true,
			ErrorCode: "low_score",
			Message:   fmt.Sprintf("score=%d min=%d", score, cfg.MinScore),
		})
	} else {
		_ = p.Store.AddLog(model.ActionLog{
			JobID:  saved.ID,
			Action: "rank",
			OK:     true,
			Message: fmt.Sprintf("score=%d", score),
		})
	}
	m.Job = &saved
	return m, nil
}

// RefilterPending re-applies RuleFilter + Rank to pending_confirm and skipped matches
// using current config/profile, so loosening settings can revive previously skipped jobs.
func (p *Pipeline) RefilterPending(ctx context.Context) (kept, dropped int, err error) {
	if p == nil || p.Store == nil || p.Ranker == nil {
		return 0, 0, fmt.Errorf("pipeline not ready")
	}
	cfg, err := p.Store.GetConfig()
	if err != nil {
		return 0, 0, err
	}
	profile, _ := p.Store.GetProfile()
	summary := ""
	if profile.Summary != "" {
		summary = profile.Summary
	}
	var list []model.MatchResult
	for _, st := range []model.JobStatus{model.StatusPendingConfirm, model.StatusSkipped} {
		part, err := p.Store.ListMatches(st)
		if err != nil {
			return 0, 0, err
		}
		list = append(list, part...)
	}
	for _, m := range list {
		job := model.Job{}
		if m.Job != nil {
			job = *m.Job
		} else {
			continue
		}
		passed, reason := RuleFilter(job, cfg)
		if !passed {
			_, err := p.Store.SaveMatch(model.MatchResult{
				JobID:          job.ID,
				RulePassed:     false,
				RuleFailReason: reason,
				Status:         model.StatusSkipped,
				Pros:           []string{},
				Risks:          []string{},
				Score:          0,
			})
			if err != nil {
				return kept, dropped, err
			}
			if m.Status == model.StatusPendingConfirm {
				dropped++
			}
			continue
		}
		score, pros, risks, err := p.Ranker.Rank(ctx, summary, job)
		if err != nil {
			return kept, dropped, err
		}
		status := model.StatusPendingConfirm
		if score < cfg.MinScore {
			status = model.StatusSkipped
			if m.Status == model.StatusPendingConfirm {
				dropped++
			}
		} else {
			kept++
		}
		if pros == nil {
			pros = []string{}
		}
		if risks == nil {
			risks = []string{}
		}
		_, err = p.Store.SaveMatch(model.MatchResult{
			JobID:      job.ID,
			RulePassed: true,
			Score:      score,
			Pros:       pros,
			Risks:      risks,
			Status:     status,
		})
		if err != nil {
			return kept, dropped, err
		}
	}
	return kept, dropped, nil
}

func (p *Pipeline) findRecentDedup(platformID string, dedupDays int) (model.MatchResult, bool, error) {
	if platformID == "" || dedupDays <= 0 {
		return model.MatchResult{}, false, nil
	}
	job, err := p.Store.GetJobByPlatformID(platformID)
	if errors.Is(err, store.ErrNotFound) {
		return model.MatchResult{}, false, nil
	}
	if err != nil {
		return model.MatchResult{}, false, err
	}
	cutoff := time.Now().UTC().AddDate(0, 0, -dedupDays)
	for _, st := range dedupStatuses {
		list, err := p.Store.ListMatches(st)
		if err != nil {
			return model.MatchResult{}, false, err
		}
		for _, m := range list {
			if m.JobID != job.ID {
				continue
			}
			if m.UpdatedAt.Before(cutoff) {
				continue
			}
			return m, true, nil
		}
	}
	return model.MatchResult{}, false, nil
}
