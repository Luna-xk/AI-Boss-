package api

import (
	"errors"
	"net/http"

	"aijianli/internal/match"
	"aijianli/internal/model"
)

func (a *API) handleJobsIngest(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeErr(w, http.StatusMethodNotAllowed, "method_not_allowed", "method not allowed")
		return
	}
	var job model.Job
	if err := decodeJSON(r, &job); err != nil {
		writeErr(w, http.StatusBadRequest, "bad_request", "invalid json")
		return
	}
	if a.pipeline == nil {
		writeErr(w, http.StatusInternalServerError, "internal", "pipeline not configured")
		return
	}
	m, err := a.pipeline.Ingest(r.Context(), job)
	if err != nil {
		if errors.Is(err, match.ErrCollectLimit) {
			writeErr(w, http.StatusTooManyRequests, "collect_limit", err.Error())
			return
		}
		writeErr(w, http.StatusInternalServerError, "internal", err.Error())
		return
	}
	writeJSON(w, http.StatusOK, m)
}

type ingestBatchReq struct {
	Jobs []model.Job `json:"jobs"`
}

type ingestBatchItem struct {
	PlatformID string            `json:"platform_id"`
	OK         bool              `json:"ok"`
	Error      string            `json:"error,omitempty"`
	Code       string            `json:"code,omitempty"`
	Match      *model.MatchResult `json:"match,omitempty"`
}

func (a *API) handleJobsIngestBatch(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeErr(w, http.StatusMethodNotAllowed, "method_not_allowed", "method not allowed")
		return
	}
	var req ingestBatchReq
	if err := decodeJSON(r, &req); err != nil {
		writeErr(w, http.StatusBadRequest, "bad_request", "invalid json")
		return
	}
	if a.pipeline == nil {
		writeErr(w, http.StatusInternalServerError, "internal", "pipeline not configured")
		return
	}
	if len(req.Jobs) == 0 {
		writeJSON(w, http.StatusOK, map[string]any{
			"ingested": 0,
			"total":    0,
			"pending":  0,
			"results":  []ingestBatchItem{},
		})
		return
	}
	// Cap one request to keep UI responsive
	jobs := req.Jobs
	if len(jobs) > 50 {
		jobs = jobs[:50]
	}

	results := make([]ingestBatchItem, 0, len(jobs))
	pending := 0
	skipped := 0
	ingested := 0
	for _, job := range jobs {
		item := ingestBatchItem{PlatformID: job.PlatformID}
		m, err := a.pipeline.Ingest(r.Context(), job)
		if err != nil {
			item.OK = false
			item.Error = err.Error()
			if errors.Is(err, match.ErrCollectLimit) {
				item.Code = "collect_limit"
			} else {
				item.Code = "internal"
			}
			results = append(results, item)
			if item.Code == "collect_limit" {
				break
			}
			continue
		}
		item.OK = true
		cp := m
		item.Match = &cp
		ingested++
		switch m.Status {
		case model.StatusPendingConfirm:
			pending++
		case model.StatusSkipped:
			skipped++
		}
		results = append(results, item)
	}

	writeJSON(w, http.StatusOK, map[string]any{
		"ingested": ingested,
		"total":    len(jobs),
		"pending":  pending,
		"skipped":  skipped,
		"results":  results,
	})
}

func (a *API) handleMatchesList(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		writeErr(w, http.StatusMethodNotAllowed, "method_not_allowed", "method not allowed")
		return
	}
	status := r.URL.Query().Get("status")
	if status == "" {
		status = string(model.StatusPendingConfirm)
	}
	list, err := a.store.ListMatches(model.JobStatus(status))
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "internal", err.Error())
		return
	}
	if list == nil {
		list = []model.MatchResult{}
	}
	writeJSON(w, http.StatusOK, list)
}

type idsBody struct {
	IDs []int64 `json:"ids"`
}

func (a *API) handleMatchesRefilter(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeErr(w, http.StatusMethodNotAllowed, "method_not_allowed", "method not allowed")
		return
	}
	if a.pipeline == nil {
		writeErr(w, http.StatusInternalServerError, "internal", "pipeline not configured")
		return
	}
	kept, dropped, err := a.pipeline.RefilterPending(r.Context())
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "internal", err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"kept": kept, "dropped": dropped})
}

func (a *API) handleMatchesConfirm(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeErr(w, http.StatusMethodNotAllowed, "method_not_allowed", "method not allowed")
		return
	}
	var body idsBody
	if err := decodeJSON(r, &body); err != nil {
		writeErr(w, http.StatusBadRequest, "bad_request", "invalid json")
		return
	}
	n, err := a.store.UpdateMatchStatus(body.IDs, model.StatusPendingConfirm, model.StatusConfirmed)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "internal", err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"updated": n})
}

func (a *API) handleMatchesSkip(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeErr(w, http.StatusMethodNotAllowed, "method_not_allowed", "method not allowed")
		return
	}
	var body idsBody
	if err := decodeJSON(r, &body); err != nil {
		writeErr(w, http.StatusBadRequest, "bad_request", "invalid json")
		return
	}
	// Allow skip from pending_confirm primarily; also try confirmed for flexibility.
	n, err := a.store.UpdateMatchStatus(body.IDs, model.StatusPendingConfirm, model.StatusSkipped)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "internal", err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"updated": n})
}
