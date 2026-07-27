package api_test

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"

	"aijianli/internal/api"
	"aijianli/internal/circuit"
	"aijianli/internal/match"
	"aijianli/internal/model"
	"aijianli/internal/resume"
	"aijianli/internal/store"
)

type fakeRanker struct{ score int }

func (f fakeRanker) Rank(ctx context.Context, summary string, job model.Job) (int, []string, []string, error) {
	return f.score, []string{"技能匹配"}, []string{"行业略偏"}, nil
}

func setupAPI(t *testing.T) (*api.API, *store.Store, *circuit.Breaker, http.Handler) {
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
		Cities:           []string{"北京"},
		Keywords:         []string{"Go"},
		SalaryMin:        20,
		SalaryMax:        40,
		MinScore:         70,
		DailyCollectMax:  50,
		DailyApplyMax:    20,
		IntervalMinSec:   8,
		IntervalMaxSec:   25,
		GreetingTemplate: "您好，我对贵司岗位很感兴趣",
		DedupDays:        14,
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

	br := circuit.NewBreaker()
	pipe := &match.Pipeline{Store: s, Ranker: fakeRanker{score: 85}}
	a := api.New(api.Deps{
		Store:      s,
		Pipeline:   pipe,
		Breaker:    br,
		Summarizer: resume.StaticSummarizer{},
	})
	mux := http.NewServeMux()
	a.Routes(mux)
	return a, s, br, mux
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

func doJSON(t *testing.T, h http.Handler, method, path string, body any) *httptest.ResponseRecorder {
	t.Helper()
	var rdr io.Reader
	if body != nil {
		b, err := json.Marshal(body)
		if err != nil {
			t.Fatal(err)
		}
		rdr = bytes.NewReader(b)
	}
	req := httptest.NewRequest(method, path, rdr)
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	rr := httptest.NewRecorder()
	h.ServeHTTP(rr, req)
	return rr
}

func TestHealthz(t *testing.T) {
	_, _, _, h := setupAPI(t)
	rr := doJSON(t, h, http.MethodGet, "/healthz", nil)
	if rr.Code != http.StatusOK {
		t.Fatalf("status=%d body=%s", rr.Code, rr.Body.String())
	}
	if rr.Body.String() != "ok" {
		t.Fatalf("body=%q", rr.Body.String())
	}
}

func TestIngestConfirmNextResultGreeted(t *testing.T) {
	_, _, _, h := setupAPI(t)

	// ingest
	rr := doJSON(t, h, http.MethodPost, "/api/jobs/ingest", qualifyingJob("boss-flow-1"))
	if rr.Code != http.StatusOK {
		t.Fatalf("ingest status=%d body=%s", rr.Code, rr.Body.String())
	}
	var ingested model.MatchResult
	if err := json.Unmarshal(rr.Body.Bytes(), &ingested); err != nil {
		t.Fatal(err)
	}
	if ingested.Status != model.StatusPendingConfirm {
		t.Fatalf("status=%s want pending_confirm", ingested.Status)
	}
	if ingested.ID == 0 {
		t.Fatal("match id empty")
	}

	// list pending
	rr = doJSON(t, h, http.MethodGet, "/api/matches?status=pending_confirm", nil)
	if rr.Code != http.StatusOK {
		t.Fatalf("matches status=%d body=%s", rr.Code, rr.Body.String())
	}
	var list []model.MatchResult
	if err := json.Unmarshal(rr.Body.Bytes(), &list); err != nil {
		t.Fatal(err)
	}
	if len(list) != 1 || list[0].Job == nil {
		t.Fatalf("list=%+v", list)
	}

	// confirm
	rr = doJSON(t, h, http.MethodPost, "/api/matches/confirm", map[string]any{"ids": []int64{ingested.ID}})
	if rr.Code != http.StatusOK {
		t.Fatalf("confirm status=%d body=%s", rr.Code, rr.Body.String())
	}

	// next
	rr = doJSON(t, h, http.MethodGet, "/api/queue/next", nil)
	if rr.Code != http.StatusOK {
		t.Fatalf("next status=%d body=%s", rr.Code, rr.Body.String())
	}
	var next map[string]any
	if err := json.Unmarshal(rr.Body.Bytes(), &next); err != nil {
		t.Fatal(err)
	}
	if next["greeting_template"] == nil || next["greeting_template"] == "" {
		t.Fatalf("missing greeting_template: %v", next)
	}
	if next["interval_min_sec"] == nil || next["interval_max_sec"] == nil {
		t.Fatalf("missing interval: %v", next)
	}
	idF, ok := next["id"].(float64)
	if !ok || int64(idF) != ingested.ID {
		t.Fatalf("next id=%v want %d", next["id"], ingested.ID)
	}

	// result greeted
	rr = doJSON(t, h, http.MethodPost, "/api/queue/result", map[string]any{
		"match_id":   ingested.ID,
		"ok":         true,
		"error_code": "",
		"message":    "",
	})
	if rr.Code != http.StatusOK {
		t.Fatalf("result status=%d body=%s", rr.Code, rr.Body.String())
	}

	rr = doJSON(t, h, http.MethodGet, "/api/matches?status=greeted", nil)
	if err := json.Unmarshal(rr.Body.Bytes(), &list); err != nil {
		t.Fatal(err)
	}
	if len(list) != 1 {
		t.Fatalf("greeted len=%d", len(list))
	}
}

func TestQueueResultAlreadyChatSkipped(t *testing.T) {
	_, s, _, h := setupAPI(t)
	pipe := &match.Pipeline{Store: s, Ranker: fakeRanker{score: 85}}
	m, err := pipe.Ingest(context.Background(), qualifyingJob("boss-already-chat-1"))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.UpdateMatchStatus([]int64{m.ID}, model.StatusPendingConfirm, model.StatusConfirmed); err != nil {
		t.Fatal(err)
	}

	rr := doJSON(t, h, http.MethodGet, "/api/queue/next", nil)
	if rr.Code != http.StatusOK {
		t.Fatalf("next status=%d body=%s", rr.Code, rr.Body.String())
	}

	rr = doJSON(t, h, http.MethodPost, "/api/queue/result", map[string]any{
		"match_id":   m.ID,
		"ok":         true,
		"error_code": "already_chat",
		"message":    "already chatting",
	})
	if rr.Code != http.StatusOK {
		t.Fatalf("result status=%d body=%s", rr.Code, rr.Body.String())
	}
	var result map[string]any
	if err := json.Unmarshal(rr.Body.Bytes(), &result); err != nil {
		t.Fatal(err)
	}
	if result["status"] != string(model.StatusSkipped) {
		t.Fatalf("status=%v want skipped", result["status"])
	}

	rr = doJSON(t, h, http.MethodGet, "/api/matches?status=skipped", nil)
	var list []model.MatchResult
	if err := json.Unmarshal(rr.Body.Bytes(), &list); err != nil {
		t.Fatal(err)
	}
	found := false
	for _, x := range list {
		if x.ID == m.ID {
			found = true
		}
	}
	if !found {
		t.Fatalf("skipped list missing id=%d: %+v", m.ID, list)
	}

	rr = doJSON(t, h, http.MethodGet, "/api/matches?status=greeted", nil)
	if err := json.Unmarshal(rr.Body.Bytes(), &list); err != nil {
		t.Fatal(err)
	}
	for _, x := range list {
		if x.ID == m.ID {
			t.Fatalf("match id=%d should not be greeted", m.ID)
		}
	}
}

func TestQueueNextBeforeConfirmReturns404(t *testing.T) {
	_, _, _, h := setupAPI(t)
	rr := doJSON(t, h, http.MethodPost, "/api/jobs/ingest", qualifyingJob("boss-noconfirm-1"))
	if rr.Code != http.StatusOK {
		t.Fatalf("ingest=%d %s", rr.Code, rr.Body.String())
	}
	rr = doJSON(t, h, http.MethodGet, "/api/queue/next", nil)
	if rr.Code != http.StatusNotFound {
		t.Fatalf("next status=%d want 404 body=%s", rr.Code, rr.Body.String())
	}
}

func TestQueueNextWhenCircuitOpenReturns423(t *testing.T) {
	_, s, br, h := setupAPI(t)
	pipe := &match.Pipeline{Store: s, Ranker: fakeRanker{score: 85}}
	m, err := pipe.Ingest(context.Background(), qualifyingJob("boss-circuit-1"))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.UpdateMatchStatus([]int64{m.ID}, model.StatusPendingConfirm, model.StatusConfirmed); err != nil {
		t.Fatal(err)
	}
	br.Open(circuit.ReasonCaptcha)

	rr := doJSON(t, h, http.MethodGet, "/api/queue/next", nil)
	if rr.Code != http.StatusLocked { // 423
		t.Fatalf("next status=%d want 423 body=%s", rr.Code, rr.Body.String())
	}
	var errBody map[string]string
	if err := json.Unmarshal(rr.Body.Bytes(), &errBody); err != nil {
		t.Fatal(err)
	}
	if errBody["code"] != circuit.ReasonCaptcha && errBody["error"] == "" {
		t.Fatalf("err body=%v", errBody)
	}
}

func TestQueueResultRiskReopensConfirmed(t *testing.T) {
	_, s, br, h := setupAPI(t)
	pipe := &match.Pipeline{Store: s, Ranker: fakeRanker{score: 85}}
	m, err := pipe.Ingest(context.Background(), qualifyingJob("boss-risk-1"))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.UpdateMatchStatus([]int64{m.ID}, model.StatusPendingConfirm, model.StatusConfirmed); err != nil {
		t.Fatal(err)
	}

	rr := doJSON(t, h, http.MethodGet, "/api/queue/next", nil)
	if rr.Code != http.StatusOK {
		t.Fatalf("next=%d %s", rr.Code, rr.Body.String())
	}

	rr = doJSON(t, h, http.MethodPost, "/api/queue/result", map[string]any{
		"match_id":   m.ID,
		"ok":         false,
		"error_code": "captcha",
		"message":    "need captcha",
	})
	if rr.Code != http.StatusOK {
		t.Fatalf("result=%d %s", rr.Code, rr.Body.String())
	}
	if !br.IsOpen() {
		t.Fatal("breaker should be open")
	}
	if br.Reason() != "captcha" {
		t.Fatalf("reason=%q", br.Reason())
	}

	listed, err := s.ListMatches(model.StatusConfirmed)
	if err != nil {
		t.Fatal(err)
	}
	if len(listed) != 1 || listed[0].ID != m.ID {
		t.Fatalf("want match back in confirmed, got %+v", listed)
	}
}

func TestConfigGetPut(t *testing.T) {
	_, _, _, h := setupAPI(t)
	rr := doJSON(t, h, http.MethodGet, "/api/config", nil)
	if rr.Code != http.StatusOK {
		t.Fatalf("get=%d %s", rr.Code, rr.Body.String())
	}
	var cfg model.SearchConfig
	if err := json.Unmarshal(rr.Body.Bytes(), &cfg); err != nil {
		t.Fatal(err)
	}
	cfg.GreetingTemplate = "新模板"
	cfg.MinScore = 80
	rr = doJSON(t, h, http.MethodPut, "/api/config", cfg)
	if rr.Code != http.StatusOK {
		t.Fatalf("put=%d %s", rr.Code, rr.Body.String())
	}
	if err := json.Unmarshal(rr.Body.Bytes(), &cfg); err != nil {
		t.Fatal(err)
	}
	if cfg.GreetingTemplate != "新模板" || cfg.MinScore != 80 {
		t.Fatalf("cfg=%+v", cfg)
	}
}

func TestProfileUploadAndGet(t *testing.T) {
	_, _, _, h := setupAPI(t)

	var buf bytes.Buffer
	w := multipart.NewWriter(&buf)
	fw, err := w.CreateFormFile("file", "resume.txt")
	if err != nil {
		t.Fatal(err)
	}
	_, _ = fw.Write([]byte("Go 工程师，5年经验，北京"))
	_ = w.WriteField("summary", `{"skills":["Go"],"years":5}`)
	_ = w.Close()

	req := httptest.NewRequest(http.MethodPost, "/api/profile/upload", &buf)
	req.Header.Set("Content-Type", w.FormDataContentType())
	rr := httptest.NewRecorder()
	h.ServeHTTP(rr, req)
	if rr.Code != http.StatusOK {
		t.Fatalf("upload=%d %s", rr.Code, rr.Body.String())
	}

	rr = doJSON(t, h, http.MethodGet, "/api/profile", nil)
	if rr.Code != http.StatusOK {
		t.Fatalf("get profile=%d %s", rr.Code, rr.Body.String())
	}
	var p map[string]any
	if err := json.Unmarshal(rr.Body.Bytes(), &p); err != nil {
		t.Fatal(err)
	}
	if p["summary"] == nil || p["summary"] == "" {
		t.Fatalf("profile=%v", p)
	}
	// raw_text may be omitted or empty for large payloads
}

func TestMatchesSkip(t *testing.T) {
	_, _, _, h := setupAPI(t)
	rr := doJSON(t, h, http.MethodPost, "/api/jobs/ingest", qualifyingJob("boss-skip-1"))
	var m model.MatchResult
	_ = json.Unmarshal(rr.Body.Bytes(), &m)
	rr = doJSON(t, h, http.MethodPost, "/api/matches/skip", map[string]any{"ids": []int64{m.ID}})
	if rr.Code != http.StatusOK {
		t.Fatalf("skip=%d %s", rr.Code, rr.Body.String())
	}
	rr = doJSON(t, h, http.MethodGet, "/api/matches?status=skipped", nil)
	var list []model.MatchResult
	_ = json.Unmarshal(rr.Body.Bytes(), &list)
	found := false
	for _, x := range list {
		if x.ID == m.ID {
			found = true
		}
	}
	if !found {
		t.Fatalf("skipped list missing id=%d: %+v", m.ID, list)
	}
}

func TestJobsIngestBatch(t *testing.T) {
	_, _, _, h := setupAPI(t)
	rr := doJSON(t, h, http.MethodPost, "/api/jobs/ingest-batch", map[string]any{
		"jobs": []model.Job{
			qualifyingJob("boss-batch-1"),
			qualifyingJob("boss-batch-2"),
			qualifyingJob("boss-batch-3"),
		},
	})
	if rr.Code != http.StatusOK {
		t.Fatalf("batch=%d %s", rr.Code, rr.Body.String())
	}
	var body map[string]any
	if err := json.Unmarshal(rr.Body.Bytes(), &body); err != nil {
		t.Fatal(err)
	}
	if int(body["ingested"].(float64)) != 3 {
		t.Fatalf("ingested=%v want 3 body=%v", body["ingested"], body)
	}
	if int(body["pending"].(float64)) < 1 {
		t.Fatalf("pending=%v", body["pending"])
	}
}

func TestCircuitOpenCloseAndReport(t *testing.T) {
	_, _, _, h := setupAPI(t)

	rr := doJSON(t, h, http.MethodPost, "/api/circuit/open", map[string]any{"reason": "selector_missing"})
	if rr.Code != http.StatusOK {
		t.Fatalf("open=%d %s", rr.Code, rr.Body.String())
	}
	rr = doJSON(t, h, http.MethodGet, "/api/circuit", nil)
	var st map[string]any
	_ = json.Unmarshal(rr.Body.Bytes(), &st)
	if st["open"] != true {
		t.Fatalf("circuit=%v", st)
	}

	rr = doJSON(t, h, http.MethodGet, "/api/report/today", nil)
	if rr.Code != http.StatusOK {
		t.Fatalf("report=%d %s", rr.Code, rr.Body.String())
	}
	var rep model.DailyReport
	if err := json.Unmarshal(rr.Body.Bytes(), &rep); err != nil {
		t.Fatal(err)
	}
	if !rep.CircuitOpen {
		t.Fatal("report.circuit_open want true")
	}

	rr = doJSON(t, h, http.MethodPost, "/api/circuit/close", nil)
	if rr.Code != http.StatusOK {
		t.Fatalf("close=%d %s", rr.Code, rr.Body.String())
	}
	rr = doJSON(t, h, http.MethodGet, "/api/circuit", nil)
	_ = json.Unmarshal(rr.Body.Bytes(), &st)
	if st["open"] != false {
		t.Fatalf("after close=%v", st)
	}
}

func TestCORSAllowsChromeExtension(t *testing.T) {
	_, _, _, h := setupAPI(t)
	req := httptest.NewRequest(http.MethodOptions, "/api/config", nil)
	req.Header.Set("Origin", "chrome-extension://abcdef")
	req.Header.Set("Access-Control-Request-Method", "GET")
	rr := httptest.NewRecorder()
	h.ServeHTTP(rr, req)
	allow := rr.Header().Get("Access-Control-Allow-Origin")
	if allow != "chrome-extension://abcdef" && !strings.HasPrefix(allow, "chrome-extension://") && allow != "*" {
		// Either echo origin or allow chrome-extension
		if allow == "" {
			t.Fatalf("missing CORS ACAO, headers=%v", rr.Header())
		}
	}
}

func TestQueueNextApplyLimitReturns429(t *testing.T) {
	_, s, _, h := setupAPI(t)
	cfg, err := s.GetConfig()
	if err != nil {
		t.Fatal(err)
	}
	cfg.DailyApplyMax = 1
	if _, err := s.UpsertConfig(cfg); err != nil {
		t.Fatal(err)
	}

	pipe := &match.Pipeline{Store: s, Ranker: fakeRanker{score: 85}}
	m1, err := pipe.Ingest(context.Background(), qualifyingJob("boss-limit-1"))
	if err != nil {
		t.Fatal(err)
	}
	m2, err := pipe.Ingest(context.Background(), qualifyingJob("boss-limit-2"))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.UpdateMatchStatus([]int64{m1.ID, m2.ID}, model.StatusPendingConfirm, model.StatusConfirmed); err != nil {
		t.Fatal(err)
	}

	rr := doJSON(t, h, http.MethodGet, "/api/queue/next", nil)
	if rr.Code != http.StatusOK {
		t.Fatalf("first next=%d %s", rr.Code, rr.Body.String())
	}
	rr = doJSON(t, h, http.MethodPost, "/api/queue/result", map[string]any{
		"match_id": m1.ID,
		"ok":       true,
	})
	if rr.Code != http.StatusOK {
		t.Fatalf("result=%d %s", rr.Code, rr.Body.String())
	}

	rr = doJSON(t, h, http.MethodGet, "/api/queue/next", nil)
	if rr.Code != http.StatusTooManyRequests {
		t.Fatalf("next status=%d want 429 body=%s", rr.Code, rr.Body.String())
	}
	var errBody map[string]string
	if err := json.Unmarshal(rr.Body.Bytes(), &errBody); err != nil {
		t.Fatal(err)
	}
	if errBody["code"] != "apply_limit" {
		t.Fatalf("code=%q want apply_limit body=%v", errBody["code"], errBody)
	}

	// Stuck match must remain confirmed (not claimed past the limit).
	listed, err := s.ListMatches(model.StatusConfirmed)
	if err != nil {
		t.Fatal(err)
	}
	found := false
	for _, x := range listed {
		if x.ID == m2.ID {
			found = true
		}
	}
	if !found {
		t.Fatalf("m2 should stay confirmed, got %+v", listed)
	}
}

func TestQueueResetExecuting(t *testing.T) {
	_, s, _, h := setupAPI(t)
	pipe := &match.Pipeline{Store: s, Ranker: fakeRanker{score: 85}}
	m, err := pipe.Ingest(context.Background(), qualifyingJob("boss-reset-exec-1"))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.UpdateMatchStatus([]int64{m.ID}, model.StatusPendingConfirm, model.StatusConfirmed); err != nil {
		t.Fatal(err)
	}
	rr := doJSON(t, h, http.MethodGet, "/api/queue/next", nil)
	if rr.Code != http.StatusOK {
		t.Fatalf("next=%d %s", rr.Code, rr.Body.String())
	}
	executing, err := s.ListMatches(model.StatusExecuting)
	if err != nil {
		t.Fatal(err)
	}
	if len(executing) != 1 || executing[0].ID != m.ID {
		t.Fatalf("want executing id=%d got %+v", m.ID, executing)
	}

	rr = doJSON(t, h, http.MethodPost, "/api/queue/reset-executing", map[string]any{})
	if rr.Code != http.StatusOK {
		t.Fatalf("reset=%d %s", rr.Code, rr.Body.String())
	}
	var body map[string]any
	if err := json.Unmarshal(rr.Body.Bytes(), &body); err != nil {
		t.Fatal(err)
	}
	if body["reset"] != float64(1) {
		t.Fatalf("reset=%v want 1", body["reset"])
	}

	confirmed, err := s.ListMatches(model.StatusConfirmed)
	if err != nil {
		t.Fatal(err)
	}
	if len(confirmed) != 1 || confirmed[0].ID != m.ID {
		t.Fatalf("want confirmed id=%d got %+v", m.ID, confirmed)
	}
	executing, err = s.ListMatches(model.StatusExecuting)
	if err != nil {
		t.Fatal(err)
	}
	if len(executing) != 0 {
		t.Fatalf("executing should be empty, got %+v", executing)
	}
}
