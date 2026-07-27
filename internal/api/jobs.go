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
