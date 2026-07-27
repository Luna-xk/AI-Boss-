package api

import (
	"encoding/json"
	"log"
	"net/http"
	"strings"

	"aijianli/internal/circuit"
	"aijianli/internal/match"
	"aijianli/internal/resume"
	"aijianli/internal/store"
)

// Deps wires store, match pipeline, circuit breaker, and resume summarizer.
type Deps struct {
	Store      *store.Store
	Pipeline   *match.Pipeline
	Breaker    *circuit.Breaker
	Summarizer resume.Summarizer
}

// API serves the local HTTP control/extension endpoints.
type API struct {
	store      *store.Store
	pipeline   *match.Pipeline
	breaker    *circuit.Breaker
	summarizer resume.Summarizer
}

func New(d Deps) *API {
	return &API{
		store:      d.Store,
		pipeline:   d.Pipeline,
		breaker:    d.Breaker,
		summarizer: d.Summarizer,
	}
}

// Routes registers all handlers on mux (including /healthz).
func (a *API) Routes(mux *http.ServeMux) {
	mux.Handle("/healthz", a.cors(http.HandlerFunc(a.handleHealthz)))
	mux.Handle("/api/config", a.cors(http.HandlerFunc(a.handleConfig)))
	mux.Handle("/api/profile/upload", a.cors(http.HandlerFunc(a.handleProfileUpload)))
	mux.Handle("/api/profile", a.cors(http.HandlerFunc(a.handleProfileGet)))
	mux.Handle("/api/jobs/ingest", a.cors(http.HandlerFunc(a.handleJobsIngest)))
	mux.Handle("/api/jobs/ingest-batch", a.cors(http.HandlerFunc(a.handleJobsIngestBatch)))
	mux.Handle("/api/matches/refilter", a.cors(http.HandlerFunc(a.handleMatchesRefilter)))
	mux.Handle("/api/matches/confirm", a.cors(http.HandlerFunc(a.handleMatchesConfirm)))
	mux.Handle("/api/matches/skip", a.cors(http.HandlerFunc(a.handleMatchesSkip)))
	mux.Handle("/api/matches", a.cors(http.HandlerFunc(a.handleMatchesList)))
	mux.Handle("/api/queue/next", a.cors(http.HandlerFunc(a.handleQueueNext)))
	mux.Handle("/api/queue/result", a.cors(http.HandlerFunc(a.handleQueueResult)))
	mux.Handle("/api/queue/reset-executing", a.cors(http.HandlerFunc(a.handleQueueResetExecuting)))
	mux.Handle("/api/circuit/close", a.cors(http.HandlerFunc(a.handleCircuitClose)))
	mux.Handle("/api/circuit/open", a.cors(http.HandlerFunc(a.handleCircuitOpen)))
	mux.Handle("/api/circuit", a.cors(http.HandlerFunc(a.handleCircuitGet)))
	mux.Handle("/api/report/today", a.cors(http.HandlerFunc(a.handleReportToday)))
}

func (a *API) handleHealthz(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		writeErr(w, http.StatusMethodNotAllowed, "method_not_allowed", "method not allowed")
		return
	}
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write([]byte("ok"))
}

func (a *API) cors(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		origin := r.Header.Get("Origin")
		if allowCORSOrigin(origin) {
			w.Header().Set("Access-Control-Allow-Origin", origin)
			w.Header().Set("Vary", "Origin")
			w.Header().Set("Access-Control-Allow-Methods", "GET, POST, PUT, OPTIONS")
			w.Header().Set("Access-Control-Allow-Headers", "Content-Type")
		}
		if r.Method == http.MethodOptions {
			w.WriteHeader(http.StatusNoContent)
			return
		}
		next.ServeHTTP(w, r)
	})
}

func allowCORSOrigin(origin string) bool {
	if origin == "" {
		return false
	}
	if strings.HasPrefix(origin, "chrome-extension://") {
		return true
	}
	if strings.HasPrefix(origin, "http://localhost") || strings.HasPrefix(origin, "https://localhost") {
		return true
	}
	if strings.HasPrefix(origin, "http://127.0.0.1") || strings.HasPrefix(origin, "https://127.0.0.1") {
		return true
	}
	return false
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	enc := json.NewEncoder(w)
	enc.SetEscapeHTML(false)
	if err := enc.Encode(v); err != nil {
		log.Printf("api: write json: %v", err)
	}
}

func writeErr(w http.ResponseWriter, status int, code, msg string) {
	writeJSON(w, status, map[string]string{
		"error": msg,
		"code":  code,
	})
}

func decodeJSON(r *http.Request, dst any) error {
	defer r.Body.Close()
	return json.NewDecoder(r.Body).Decode(dst)
}

var riskErrorCodes = map[string]struct{}{
	circuit.ReasonCaptcha:         {},
	circuit.ReasonRateLimit:       {},
	circuit.ReasonLoginRequired:   {},
	circuit.ReasonSelectorMissing: {},
}

func isRiskErrorCode(code string) bool {
	_, ok := riskErrorCodes[code]
	return ok
}
