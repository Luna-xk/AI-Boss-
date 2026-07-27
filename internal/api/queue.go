package api

import (
	"errors"
	"log"
	"net/http"

	"aijianli/internal/model"
	"aijianli/internal/store"
)

func (a *API) handleQueueNext(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		writeErr(w, http.StatusMethodNotAllowed, "method_not_allowed", "method not allowed")
		return
	}
	if a.breaker != nil && a.breaker.IsOpen() {
		reason := a.breaker.Reason()
		writeErr(w, http.StatusLocked, reason, "circuit open: "+reason)
		return
	}
	cfg, err := a.store.GetConfig()
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "internal", err.Error())
		return
	}
	// Hard stop: DailyApplyMax counts successful greets today (status=greeted).
	// BurstLimit is advisory — extension already sleeps between actions via interval_*.
	greeted, err := a.store.CountGreetedToday()
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "internal", err.Error())
		return
	}
	if cfg.DailyApplyMax > 0 && greeted >= cfg.DailyApplyMax {
		writeErr(w, http.StatusTooManyRequests, "apply_limit", "daily apply max reached")
		return
	}
	m, err := a.store.ClaimNextConfirmed()
	if err != nil {
		if errors.Is(err, store.ErrNotFound) {
			writeErr(w, http.StatusNotFound, "not_found", "no confirmed match")
			return
		}
		writeErr(w, http.StatusInternalServerError, "internal", err.Error())
		return
	}

	out := map[string]any{
		"id":                m.ID,
		"job_id":            m.JobID,
		"rule_passed":       m.RulePassed,
		"rule_fail_reason":  m.RuleFailReason,
		"score":             m.Score,
		"pros":              m.Pros,
		"risks":             m.Risks,
		"status":            m.Status,
		"updated_at":        m.UpdatedAt,
		"job":               m.Job,
		"greeting_template": cfg.GreetingTemplate,
		"interval_min_sec":  cfg.IntervalMinSec,
		"interval_max_sec":  cfg.IntervalMaxSec,
		"burst_limit":       cfg.BurstLimit,
		"daily_apply_max":   cfg.DailyApplyMax,
		"greeted_today":     greeted,
	}
	writeJSON(w, http.StatusOK, out)
}

type queueResultBody struct {
	MatchID   int64  `json:"match_id"`
	OK        bool   `json:"ok"`
	ErrorCode string `json:"error_code"`
	Message   string `json:"message"`
}

func (a *API) handleQueueResult(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeErr(w, http.StatusMethodNotAllowed, "method_not_allowed", "method not allowed")
		return
	}
	var body queueResultBody
	if err := decodeJSON(r, &body); err != nil {
		writeErr(w, http.StatusBadRequest, "bad_request", "invalid json")
		return
	}
	if body.MatchID == 0 {
		writeErr(w, http.StatusBadRequest, "bad_request", "match_id required")
		return
	}

	to := model.StatusFailed
	if body.OK {
		to = model.StatusGreeted
		if body.ErrorCode == "already_chat" {
			to = model.StatusSkipped
		}
		if a.breaker != nil {
			a.breaker.RecordSuccess()
		}
	} else if isRiskErrorCode(body.ErrorCode) {
		// Keep in queue for retry after human clears breaker.
		to = model.StatusConfirmed
		if a.breaker != nil {
			a.breaker.Open(body.ErrorCode)
		}
		log.Printf("api: risk error_code=%s match_id=%d → confirmed + breaker open", body.ErrorCode, body.MatchID)
	} else if a.breaker != nil {
		a.breaker.RecordFailure(3)
	}

	n, err := a.store.UpdateMatchStatus([]int64{body.MatchID}, model.StatusExecuting, to)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "internal", err.Error())
		return
	}
	if n == 0 {
		writeErr(w, http.StatusConflict, "conflict", "match not in executing status")
		return
	}

	jobID := int64(0)
	// Best-effort job_id for log: look up via executing was already transitioned;
	// use match list by target status.
	lists, _ := a.store.ListMatches(to)
	for _, m := range lists {
		if m.ID == body.MatchID {
			jobID = m.JobID
			break
		}
	}
	_ = a.store.AddLog(model.ActionLog{
		JobID:     jobID,
		Action:    "queue_result",
		OK:        body.OK,
		ErrorCode: body.ErrorCode,
		Message:   body.Message,
	})

	writeJSON(w, http.StatusOK, map[string]any{
		"updated": n,
		"status":  to,
	})
}

func (a *API) handleQueueResetExecuting(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeErr(w, http.StatusMethodNotAllowed, "method_not_allowed", "method not allowed")
		return
	}
	n, err := a.store.ResetExecutingToConfirmed()
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "internal", err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"reset": n})
}
