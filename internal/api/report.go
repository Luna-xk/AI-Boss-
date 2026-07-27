package api

import (
	"net/http"
)

func (a *API) handleCircuitGet(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		writeErr(w, http.StatusMethodNotAllowed, "method_not_allowed", "method not allowed")
		return
	}
	open := false
	reason := ""
	if a.breaker != nil {
		open = a.breaker.IsOpen()
		reason = a.breaker.Reason()
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"open":   open,
		"reason": reason,
	})
}

func (a *API) handleCircuitClose(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeErr(w, http.StatusMethodNotAllowed, "method_not_allowed", "method not allowed")
		return
	}
	if a.breaker != nil {
		a.breaker.Close()
	}
	writeJSON(w, http.StatusOK, map[string]any{"open": false, "reason": ""})
}

type circuitOpenBody struct {
	Reason string `json:"reason"`
}

func (a *API) handleCircuitOpen(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeErr(w, http.StatusMethodNotAllowed, "method_not_allowed", "method not allowed")
		return
	}
	var body circuitOpenBody
	if err := decodeJSON(r, &body); err != nil {
		writeErr(w, http.StatusBadRequest, "bad_request", "invalid json")
		return
	}
	if body.Reason == "" {
		body.Reason = "manual"
	}
	if a.breaker != nil {
		a.breaker.Open(body.Reason)
	}
	writeJSON(w, http.StatusOK, map[string]any{"open": true, "reason": body.Reason})
}

func (a *API) handleReportToday(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		writeErr(w, http.StatusMethodNotAllowed, "method_not_allowed", "method not allowed")
		return
	}
	rep, err := a.store.DailyReport("")
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "internal", err.Error())
		return
	}
	if a.breaker != nil {
		rep.CircuitOpen = a.breaker.IsOpen()
	}
	writeJSON(w, http.StatusOK, rep)
}
