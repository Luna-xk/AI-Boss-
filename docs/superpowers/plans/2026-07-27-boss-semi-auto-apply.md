# Boss 半自动投递助手 Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** 在本机跑通「简历 + 条件 → Boss 扩展采集 → 规则/LLM 匹配 → 网页确认 → 开聊并发送模板招呼 → 日报」，且遇风控即熔断。

**Architecture:** Go 后端托管 SQLite 与静态控制台，暴露本机 HTTP API；Chrome MV3 扩展在 `zhipin.com` 采集与执行；匹配为规则硬筛后 LLM 精排；只有「已确认待执行」状态的岗位允许扩展执行。

**Tech Stack:** Go 1.22+、SQLite（`modernc.org/sqlite`）、标准库 `net/http`、轻量静态前端（HTML/CSS/JS）、Chrome Extension Manifest V3、OpenAI 兼容 LLM HTTP API。

## Global Constraints

- 第一期仅 Boss 直聘；「投递」=「立即沟通」+ 一条模板招呼，不多轮对话。
- 半自动：未在控制台确认的岗位，扩展禁止执行。
- 本机优先：默认监听 `127.0.0.1:8787`；不存 Boss 密码。
- 不实现自动绕过验证码；熔断后保留队列等待人工继续。
- 简历格式：PDF / docx / 纯文本；LLM Key 仅本机配置。
- **Git：** 用户要求默认不提交；各任务末尾的 Commit 步骤一律跳过，除非用户明确要求提交。
- Spec：`docs/superpowers/specs/2026-07-27-boss-semi-auto-apply-design.md`

---

## File Structure

```text
aijianli/
├── cmd/server/main.go                 # 入口：DB、路由、静态资源、:8787
├── go.mod
├── internal/
│   ├── model/model.go                 # 领域类型与岗位状态常量
│   ├── store/store.go                 # SQLite 读写
│   ├── store/store_test.go
│   ├── resume/parse.go                # 简历文本抽取 + 摘要
│   ├── resume/parse_test.go
│   ├── match/rules.go                 # 规则硬筛
│   ├── match/rules_test.go
│   ├── match/rank.go                  # LLM 精排
│   ├── match/rank_test.go
│   ├── match/pipeline.go              # 采集入库 → 筛 → 排 → 待确认
│   ├── match/pipeline_test.go
│   ├── circuit/breaker.go             # 熔断状态
│   ├── circuit/breaker_test.go
│   ├── api/api.go                     # HTTP handlers 注册
│   ├── api/profile.go
│   ├── api/config.go
│   ├── api/jobs.go
│   ├── api/queue.go
│   ├── api/report.go
│   ├── api/api_test.go
│   └── llm/client.go                  # OpenAI 兼容客户端
├── web/
│   ├── index.html                     # 待确认页（默认首页）
│   ├── settings.html
│   ├── report.html
│   ├── app.css
│   └── app.js
├── extension/
│   ├── manifest.json
│   ├── popup.html
│   ├── popup.js
│   ├── background.js
│   ├── content.js
│   └── lib/api.js
├── data/                              # 运行时 SQLite（gitignore）
└── README.md
```

---

### Task 1: 项目脚手架与领域模型

**Files:**
- Create: `go.mod`
- Create: `internal/model/model.go`
- Create: `cmd/server/main.go`
- Create: `.gitignore`
- Create: `README.md`

**Interfaces:**
- Consumes: 无
- Produces: `model.JobStatus` 常量；`Profile`、`SearchConfig`、`Job`、`MatchResult`、`ActionLog`、`DailyReport` 结构体

- [ ] **Step 1: 初始化 Go module**

```bash
cd /Users/luna_xk/go/aijianli
go mod init aijianli
```

Expected: 生成 `go.mod`，module path 为 `aijianli`。

- [ ] **Step 2: 写入领域模型**

```go
// internal/model/model.go
package model

import "time"

type JobStatus string

const (
	StatusCollected       JobStatus = "collected"         // 采集中/已入库未匹配完
	StatusPendingConfirm  JobStatus = "pending_confirm"   // 已匹配待确认
	StatusConfirmed       JobStatus = "confirmed"         // 已确认待执行
	StatusExecuting       JobStatus = "executing"
	StatusGreeted         JobStatus = "greeted"           // 已打招呼
	StatusFailed          JobStatus = "failed"
	StatusSkipped         JobStatus = "skipped"
)

type Profile struct {
	ID        int64     `json:"id"`
	RawPath   string    `json:"raw_path"`
	RawText   string    `json:"raw_text"`
	Summary   string    `json:"summary"` // 结构化摘要（JSON 或纯文本）
	UpdatedAt time.Time `json:"updated_at"`
}

type SearchConfig struct {
	ID              int64    `json:"id"`
	Cities          []string `json:"cities"`
	SalaryMin       int      `json:"salary_min"` // K/月
	SalaryMax       int      `json:"salary_max"`
	Keywords        []string `json:"keywords"`
	ExcludeKeywords []string `json:"exclude_keywords"`
	ExcludeCompanies []string `json:"exclude_companies"`
	MinScore        int      `json:"min_score"`
	DailyCollectMax int      `json:"daily_collect_max"`
	DailyApplyMax   int      `json:"daily_apply_max"`
	IntervalMinSec  int      `json:"interval_min_sec"`
	IntervalMaxSec  int      `json:"interval_max_sec"`
	BurstLimit      int      `json:"burst_limit"`
	GreetingTemplate string  `json:"greeting_template"`
	AllowRemote     bool     `json:"allow_remote"`
	YearsMax        int      `json:"years_max"` // 0=不限
	DedupDays       int      `json:"dedup_days"`
}

type Job struct {
	ID         int64     `json:"id"`
	PlatformID string    `json:"platform_id"`
	Title      string    `json:"title"`
	Company    string    `json:"company"`
	SalaryText string    `json:"salary_text"`
	SalaryMin  int       `json:"salary_min"`
	SalaryMax  int       `json:"salary_max"`
	City       string    `json:"city"`
	JD         string    `json:"jd"`
	URL        string    `json:"url"`
	CollectedAt time.Time `json:"collected_at"`
}

type MatchResult struct {
	ID           int64     `json:"id"`
	JobID        int64     `json:"job_id"`
	RulePassed   bool      `json:"rule_passed"`
	RuleFailReason string  `json:"rule_fail_reason,omitempty"`
	Score        int       `json:"score"`
	Pros         []string  `json:"pros"`
	Risks        []string  `json:"risks"`
	Status       JobStatus `json:"status"`
	UpdatedAt    time.Time `json:"updated_at"`
	Job          *Job      `json:"job,omitempty"`
}

type ActionLog struct {
	ID        int64     `json:"id"`
	JobID     int64     `json:"job_id"`
	Action    string    `json:"action"`
	OK        bool      `json:"ok"`
	ErrorCode string    `json:"error_code,omitempty"`
	Message   string    `json:"message,omitempty"`
	CreatedAt time.Time `json:"created_at"`
}

type DailyReport struct {
	Date           string `json:"date"`
	Collected      int    `json:"collected"`
	RuleRejected   int    `json:"rule_rejected"`
	PendingConfirm int    `json:"pending_confirm"`
	Confirmed      int    `json:"confirmed"`
	Greeted        int    `json:"greeted"`
	Failed         int    `json:"failed"`
	Skipped        int    `json:"skipped"`
	CircuitOpen    bool   `json:"circuit_open"`
}
```

- [ ] **Step 3: 最小可启动 main**

```go
// cmd/server/main.go
package main

import (
	"fmt"
	"log"
	"net/http"
)

func main() {
	mux := http.NewServeMux()
	mux.HandleFunc("/healthz", func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte("ok"))
	})
	addr := "127.0.0.1:8787"
	fmt.Println("listening on", addr)
	log.Fatal(http.ListenAndServe(addr, mux))
}
```

- [ ] **Step 4: 验证启动**

```bash
go run ./cmd/server
# 另一终端
curl -s http://127.0.0.1:8787/healthz
```

Expected: 输出 `ok`。

- [ ] **Step 5: 写入 .gitignore 与 README 骨架**

`.gitignore` 包含：`data/`、`.env`、`*.db`、`node_modules/`、`.DS_Store`。  
`README.md` 写明：本机启动、扩展加载、默认端口 `8787`、半自动确认原则。

- [ ] **Step 6: Commit** — 跳过（用户要求暂不提交 git）

---

### Task 2: SQLite Store

**Files:**
- Create: `internal/store/store.go`
- Create: `internal/store/store_test.go`
- Modify: `cmd/server/main.go`
- Modify: `go.mod` / `go.sum`（添加 `modernc.org/sqlite`）

**Interfaces:**
- Consumes: `model.*`
- Produces:
  - `func Open(path string) (*Store, error)`
  - `func (s *Store) Migrate() error`
  - `func (s *Store) UpsertProfile(p model.Profile) (model.Profile, error)`
  - `func (s *Store) GetProfile() (model.Profile, error)`
  - `func (s *Store) UpsertConfig(c model.SearchConfig) (model.SearchConfig, error)`
  - `func (s *Store) GetConfig() (model.SearchConfig, error)`
  - `func (s *Store) UpsertJob(j model.Job) (model.Job, bool, error)` // bool=inserted
  - `func (s *Store) GetJobByPlatformID(id string) (model.Job, error)`
  - `func (s *Store) SaveMatch(m model.MatchResult) (model.MatchResult, error)`
  - `func (s *Store) ListMatches(status model.JobStatus) ([]model.MatchResult, error)`
  - `func (s *Store) UpdateMatchStatus(ids []int64, from, to model.JobStatus) (int64, error)`
  - `func (s *Store) ClaimNextConfirmed() (model.MatchResult, error)` // → executing
  - `func (s *Store) AddLog(l model.ActionLog) error`
  - `func (s *Store) DailyReport(day string) (model.DailyReport, error)`
  - `func (s *Store) CountActionsToday(action string) (int, error)`

- [ ] **Step 1: 写失败测试（内存 DB 迁移 + UpsertJob 去重）**

```go
// internal/store/store_test.go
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
```

- [ ] **Step 2: 跑测试确认失败**

```bash
go test ./internal/store/ -v
```

Expected: FAIL（`store` 包不存在或 `Open` 未定义）。

- [ ] **Step 3: 实现 Store**

实现要点：
- 使用 `database/sql` + `_ "modernc.org/sqlite"`
- 表：`profiles`、`search_configs`（单行 id=1）、`jobs`（`platform_id` UNIQUE）、`match_results`、`action_logs`
- JSON 数组字段（cities/keywords 等）存 TEXT JSON
- `UpdateMatchStatus` 仅当当前状态=`from` 时更新
- `ClaimNextConfirmed`：事务内选一条 `status=confirmed` 更新为 `executing` 并返回（含 Job）
- 默认 `SearchConfig`：`MinScore=70`，`DailyCollectMax=50`，`DailyApplyMax=20`，`IntervalMinSec=8`，`IntervalMaxSec=25`，`BurstLimit=10`，`DedupDays=14`

- [ ] **Step 4: 跑测试确认通过**

```bash
go test ./internal/store/ -v
```

Expected: PASS。

- [ ] **Step 5: main 打开 `data/app.db` 并 Migrate**

```go
s, err := store.Open("data/app.db")
// Migrate; defer Close
```

- [ ] **Step 6: Commit** — 跳过

---

### Task 3: 简历解析

**Files:**
- Create: `internal/resume/parse.go`
- Create: `internal/resume/parse_test.go`
- Create: `internal/llm/client.go`

**Interfaces:**
- Consumes: LLM client（可注入 fake）
- Produces:
  - `func ExtractText(filename string, content []byte) (string, error)`
  - `type Summarizer interface { Summarize(ctx context.Context, raw string) (string, error) }`
  - `func Parse(ctx context.Context, filename string, content []byte, sum Summarizer) (rawText, summary string, err error)`
  - `llm.Client`：`func (c *Client) ChatJSON(ctx context.Context, system, user string, out any) error`

- [ ] **Step 1: 写失败测试**

```go
func TestExtractTextPlain(t *testing.T) {
	text, err := resume.ExtractText("me.txt", []byte("熟悉 Go 与分布式"))
	if err != nil || !strings.Contains(text, "Go") {
		t.Fatalf("got %q err=%v", text, err)
	}
}
```

- [ ] **Step 2: 跑测试确认失败**

```bash
go test ./internal/resume/ -v
```

Expected: FAIL。

- [ ] **Step 3: 实现 ExtractText**

- `.txt` / `.md`：按 UTF-8 读（非法序列用 replacement）
- `.pdf`：用纯 Go 库 `github.com/ledongthuc/pdf` 抽文本；失败返回明确 error
- `.docx`：解析 zip 内 `word/document.xml` 去标签取文本（标准库 `archive/zip` + `encoding/xml` 即可）
- 其他扩展名：返回 `unsupported resume type`

- [ ] **Step 4: 实现 LLM client 与 Summarizer**

`internal/llm/client.go`：
- 环境变量：`AIJIANLI_LLM_BASE`（默认 `https://api.openai.com/v1`）、`AIJIANLI_LLM_API_KEY`、`AIJIANLI_LLM_MODEL`（默认 `gpt-4o-mini`）
- `ChatJSON`：POST `/chat/completions`，要求模型只返回 JSON；反序列化到 `out`

简历摘要 prompt 要求输出 JSON：`skills`、`years`、`cities`、`salary_expect`、`highlights`；`Summarize` 将其 `json.Marshal` 成字符串存库。

提供 `resume.StaticSummarizer`（测试用，原样截断返回）以便无 Key 时手工粘贴摘要。

- [ ] **Step 5: 跑测试**

```bash
go test ./internal/resume/ ./internal/llm/ -v
```

Expected: PASS（llm 包可只测 URL 拼接/错误包装，不打真实网）。

- [ ] **Step 6: Commit** — 跳过

---

### Task 4: 规则硬筛

**Files:**
- Create: `internal/match/rules.go`
- Create: `internal/match/rules_test.go`

**Interfaces:**
- Consumes: `model.Job`, `model.SearchConfig`
- Produces: `func RuleFilter(job model.Job, cfg model.SearchConfig) (passed bool, reason string)`

- [ ] **Step 1: 写失败测试**

```go
func TestRuleFilterKeywordAndCity(t *testing.T) {
	cfg := model.SearchConfig{
		Cities: []string{"北京"}, Keywords: []string{"Go"},
		SalaryMin: 20, SalaryMax: 40, MinScore: 70,
	}
	job := model.Job{Title: "Go 开发", City: "北京", SalaryMin: 25, SalaryMax: 35, JD: "Go Kafka"}
	ok, reason := match.RuleFilter(job, cfg)
	if !ok {
		t.Fatalf("want pass, got %s", reason)
	}
	job.City = "上海"
	ok, _ = match.RuleFilter(job, cfg)
	if ok {
		t.Fatal("want reject city")
	}
}
```

再补用例：排除公司、排除词、薪资无交集、关键词未命中、`AllowRemote` 时城市含「远程」通过。

- [ ] **Step 2: 跑测试确认失败**

```bash
go test ./internal/match/ -run RuleFilter -v
```

Expected: FAIL。

- [ ] **Step 3: 实现 RuleFilter**

匹配不区分大小写；城市精确或包含；薪资：若 job 的 min/max 均为 0 则跳过薪资检查（扩展未能解析时放行到 LLM）；年限：若 `YearsMax>0` 且 JD 中解析到「要求 N 年」且 N>`YearsMax`+1 则拒绝。

- [ ] **Step 4: 跑测试确认通过**

```bash
go test ./internal/match/ -run RuleFilter -v
```

Expected: PASS。

- [ ] **Step 5: Commit** — 跳过

---

### Task 5: LLM 精排与匹配管道

**Files:**
- Create: `internal/match/rank.go`
- Create: `internal/match/pipeline.go`
- Create: `internal/match/rank_test.go`
- Create: `internal/match/pipeline_test.go`

**Interfaces:**
- Consumes: `RuleFilter`, `store.Store`, `llm.Client`
- Produces:
  - `type Ranker interface { Rank(ctx context.Context, summary string, job model.Job) (score int, pros, risks []string, err error) }`
  - `type Pipeline struct { Store *store.Store; Ranker Ranker }`
  - `func (p *Pipeline) Ingest(ctx context.Context, job model.Job) (model.MatchResult, error)`

`Ingest` 行为：
1. 若 `DedupDays` 内已有同 `platform_id` 且状态为 greeted/failed/skipped/confirmed/executing/pending_confirm → 记 log，返回 skipped 或不更新
2. `UpsertJob`
3. `RuleFilter`；失败则 `SaveMatch`（rule_passed=false, status=skipped）+ log `rule_reject`
4. 通过则 `Rank`；`score < MinScore` → status=skipped + log；否则 status=`pending_confirm`
5. 检查今日采集数，超过 `DailyCollectMax` 返回 error `collect_limit`

- [ ] **Step 1: 写失败测试（fake Ranker）**

```go
type fakeRanker struct{ score int }

func (f fakeRanker) Rank(ctx context.Context, summary string, job model.Job) (int, []string, []string, error) {
	return f.score, []string{"技能匹配"}, []string{"行业略偏"}, nil
}

func TestPipelineIngestPending(t *testing.T) {
	// open temp store, seed config+profile, Ingest 合格 job
	// expect status pending_confirm, score 85
}
```

- [ ] **Step 2: 跑测试确认失败**

```bash
go test ./internal/match/ -v
```

Expected: FAIL。

- [ ] **Step 3: 实现 Rank 与 Pipeline**

`LLMRanker` prompt 要求严格 JSON：`{"score":0-100,"pros":[],"risks":[]}`。  
测试用 `fakeRanker`，不打真实 LLM。

- [ ] **Step 4: 跑测试确认通过**

```bash
go test ./internal/match/ -v
```

Expected: PASS。

- [ ] **Step 5: Commit** — 跳过

---

### Task 6: 熔断器

**Files:**
- Create: `internal/circuit/breaker.go`
- Create: `internal/circuit/breaker_test.go`

**Interfaces:**
- Consumes: 无（进程内状态；可选持久化到 store key-value，第一期内存即可，重启解除）
- Produces:
  - `type Breaker struct`（并发安全）
  - `func (b *Breaker) Open(reason string)`
  - `func (b *Breaker) Close()`
  - `func (b *Breaker) IsOpen() bool`
  - `func (b *Breaker) Reason() string`
  - `func (b *Breaker) RecordFailure(consecutiveLimit int) (opened bool)`
  - `func (b *Breaker) RecordSuccess()`

风控错误码常量：`captcha`、`rate_limit`、`login_required`、`selector_missing` → 调用方直接 `Open`。

- [ ] **Step 1: 写测试：连续 3 次失败打开；成功清零**

- [ ] **Step 2: 跑测试确认失败 → Step 3 实现 → Step 4 通过**

```bash
go test ./internal/circuit/ -v
```

- [ ] **Step 5: Commit** — 跳过

---

### Task 7: HTTP API（配置 / 简历 / 岗位 / 队列 / 日报）

**Files:**
- Create: `internal/api/api.go`
- Create: `internal/api/profile.go`
- Create: `internal/api/config.go`
- Create: `internal/api/jobs.go`
- Create: `internal/api/queue.go`
- Create: `internal/api/report.go`
- Create: `internal/api/api_test.go`
- Modify: `cmd/server/main.go`

**Interfaces:**
- Consumes: `store.Store`, `match.Pipeline`, `circuit.Breaker`, `resume.Parse`
- Produces: 下列路由（JSON，CORS 允许 `chrome-extension://*` 与本机）

| Method | Path | 行为 |
|--------|------|------|
| GET | `/healthz` | ok |
| GET/PUT | `/api/config` | 读写 SearchConfig |
| POST | `/api/profile/upload` | multipart `file`；可选 form `summary` 跳过 LLM |
| GET | `/api/profile` | 当前档案（不含超大 raw 可选） |
| POST | `/api/jobs/ingest` | body=`Job` JSON；走 Pipeline.Ingest（扩展采集） |
| GET | `/api/matches?status=pending_confirm` | 列表含 Job |
| POST | `/api/matches/confirm` | `{"ids":[1,2]}` → confirmed |
| POST | `/api/matches/skip` | `{"ids":[1,2]}` → skipped |
| GET | `/api/queue/next` | 熔断则 423+reason；否则 ClaimNextConfirmed；附 `greeting_template` 与 interval 建议 |
| POST | `/api/queue/result` | `{"match_id":1,"ok":true,"error_code":"","message":""}` → greeted/failed；风控码则 Open breaker |
| POST | `/api/circuit/close` | 人工解除熔断 |
| GET | `/api/circuit` | `{open,reason}` |
| GET | `/api/report/today` | DailyReport |

- [ ] **Step 1: 用 `httptest` 写 API 测试：ingest → pending → confirm → next → result greeted**

使用 fake Ranker 注入 Pipeline；覆盖：未 confirm 时 `next` 返回 404；熔断时 423。

- [ ] **Step 2: 跑测试确认失败**

```bash
go test ./internal/api/ -v
```

Expected: FAIL。

- [ ] **Step 3: 实现 handlers + `api.New(deps).Routes(mux)`**

统一错误 JSON：`{"error":"...","code":"..."}`。  
`/api/queue/result`：若 `error_code` ∈ {captcha, rate_limit, login_required, selector_missing} → `breaker.Open` 且 match 回到 `confirmed`（不丢队列）或保持 `failed` 但同批停止——**规格要求保留待执行**：将该条标 `failed` 或重新放回 `confirmed`；采用 **放回 `confirmed`** 以便人工后重试，并写 log。

- [ ] **Step 4: 跑测试确认通过**

```bash
go test ./internal/api/ -v
```

Expected: PASS。

- [ ] **Step 5: main 挂载 API 与 `web/` 静态目录**

```go
mux.Handle("/", http.FileServer(http.Dir("web")))
```

- [ ] **Step 6: Commit** — 跳过

---

### Task 8: Web 控制台

**Files:**
- Create: `web/index.html`（待确认）
- Create: `web/settings.html`
- Create: `web/report.html`
- Create: `web/app.css`
- Create: `web/app.js`

**Interfaces:**
- Consumes: Task 7 API
- Produces: 可在浏览器完成设置、确认、看日报

- [ ] **Step 1: `app.js` 封装 `api(path, opts)` 指向 `http://127.0.0.1:8787`**

- [ ] **Step 2: 实现 settings.html**

表单字段对齐 `SearchConfig` + 简历上传（`<input type=file>`）+ 打招呼模板 textarea；保存调 `PUT /api/config` 与 `POST /api/profile/upload`。

- [ ] **Step 3: 实现 index.html 待确认页**

表格列：勾选、分数、岗位、公司、薪资、匹配点/风险点、链接；按钮：全选≥MinScore、确认投递、忽略；轮询或手动刷新 `GET /api/matches?status=pending_confirm`。

- [ ] **Step 4: 实现 report.html**

展示 `GET /api/report/today` 与熔断状态；提供「解除熔断」按钮 → `POST /api/circuit/close`。

- [ ] **Step 5: 手工验收**

```bash
go run ./cmd/server
# 浏览器打开 http://127.0.0.1:8787/settings.html
# 用 curl 模拟 ingest 一条，再在首页确认
```

Expected: 列表可见；确认后 `status` 变为 confirmed（可用 curl GET 验证）。

- [ ] **Step 6: Commit** — 跳过

---

### Task 9: Chrome 扩展脚手架与后端客户端

**Files:**
- Create: `extension/manifest.json`
- Create: `extension/lib/api.js`
- Create: `extension/background.js`
- Create: `extension/popup.html`
- Create: `extension/popup.js`

**Interfaces:**
- Consumes: 本机 API
- Produces: Popup 显示连接状态；background 可 `fetch` 本机

- [ ] **Step 1: manifest.json（MV3）**

```json
{
  "manifest_version": 3,
  "name": "AI简历 Boss 助手",
  "version": "0.1.0",
  "permissions": ["storage", "activeTab", "scripting"],
  "host_permissions": [
    "http://127.0.0.1:8787/*",
    "*://*.zhipin.com/*"
  ],
  "action": { "default_popup": "popup.html" },
  "background": { "service_worker": "background.js" },
  "content_scripts": [{
    "matches": ["*://*.zhipin.com/*"],
    "js": ["content.js"],
    "run_at": "document_idle"
  }]
}
```

- [ ] **Step 2: `lib/api.js` + background 消息桥**

```js
// 提供 healthz / ingest / next / result / circuit
export async function healthz() {
  const r = await fetch("http://127.0.0.1:8787/healthz");
  return r.ok;
}
```

（若 service worker 不便用 export，改为同文件函数 + `importScripts` 或打包为单文件；第一期允许把 api 函数直接写在 `background.js`。）

- [ ] **Step 3: popup UI**

显示：后端在线/离线；按钮「开始采集」「停止采集」「开始执行」「暂停执行」；熔断文案。

- [ ] **Step 4: 手工加载扩展**

Chrome → 扩展 → 开发者模式 → 加载 `extension/` → 打开 popup → 后端启动时显示在线。

- [ ] **Step 5: Commit** — 跳过

---

### Task 10: 扩展采集（content script）

**Files:**
- Create: `extension/content.js`
- Modify: `extension/background.js`
- Modify: `extension/popup.js`

**Interfaces:**
- Consumes: `POST /api/jobs/ingest`
- Produces: 从职位列表/详情页解析岗位并上报

- [ ] **Step 1: 定义上报 JSON 形状（与 Go `model.Job` 对齐）**

```js
{
  platform_id: "",
  title: "",
  company: "",
  salary_text: "",
  salary_min: 0,
  salary_max: 0,
  city: "",
  jd: "",
  url: ""
}
```

- [ ] **Step 2: 实现解析函数（选择器集中放在 `content.js` 顶部常量）**

第一期策略（降低对单页结构的脆弱性）：
- 优先支持**职位详情页**：从 URL 提取 job id；读标题/公司/薪资/城市/JD 文本容器
- 列表页：收集可见卡片的 id/title/company/salary/city/url，JD 可先空；后台逐个打开详情补全（可选，第一期可要求用户停留详情页点「采集本页」）

实现 Popup「采集本页」→ `chrome.tabs.sendMessage` → content 返回 job → background `ingest`。

薪资解析：`(\d+)-(\d+)K` → min/max；失败则 0。

- [ ] **Step 3: 选择器失效时**

返回 `{error_code:"selector_missing"}`，background 调 `POST /api/queue/result` 或专门 `POST /api/circuit`——新增若尚无则用已有：`POST /api/queue/result` 不适合无 match 时；在 API 增加：

`POST /api/circuit/open` body `{"reason":"selector_missing"}`  

若 Task 7 未含此路由，本任务一并补上与测试。

- [ ] **Step 4: 手工验收**

登录 Boss → 打开一岗位详情 → 点采集本页 → 控制台待确认或 report 中 collected+1（若规则未过则 skipped）。

- [ ] **Step 5: Commit** — 跳过

---

### Task 11: 扩展执行开聊 + 模板招呼

**Files:**
- Modify: `extension/content.js`
- Modify: `extension/background.js`
- Modify: `extension/popup.js`

**Interfaces:**
- Consumes: `GET /api/queue/next`、`POST /api/queue/result`、config 中的模板
- Produces: 仅执行 confirmed 任务；限速；风控熔断

- [ ] **Step 1: background 执行循环（伪代码必须落实）**

```js
async function runExecuteLoop(shouldStop) {
  while (!shouldStop()) {
    const circuit = await getCircuit();
    if (circuit.open) break;
    const task = await fetchNext(); // 404 => break
    if (!task) break;
    try {
      await openJobTab(task.job.url);
      const res = await sendToContent({ type: "GREET", template: task.greeting_template });
      await postResult({ match_id: task.id, ok: res.ok, error_code: res.error_code, message: res.message });
      if (["captcha","rate_limit","login_required","selector_missing"].includes(res.error_code)) break;
      await sleep(randomBetween(task.interval_min_sec, task.interval_max_sec) * 1000);
    } catch (e) {
      await postResult({ match_id: task.id, ok: false, error_code: "exception", message: String(e) });
    }
  }
}
```

- [ ] **Step 2: content `GREET` 处理**

1. 检测验证码/登录墙 DOM → `{ok:false, error_code:"captcha"|"login_required"}`
2. 点击「立即沟通」类按钮（文案/选择器常量可配置）
3. 在聊天输入框填入 `template` 并发送
4. 成功 → `{ok:true}`
5. 若显示已沟通过 → `{ok:true, error_code:"already_chat"}` 并由后端标 greeted 或 skipped（API：`already_chat` 视为成功类业务跳过，status=`skipped`）

- [ ] **Step 3: 防护**

content 在执行前不读取本地「是否该投」以外的逻辑；**必须**由 background 提供的 next 任务驱动。禁止对任意页面按钮批量点击。

- [ ] **Step 4: 手工验收**

控制台确认 1 条 → 扩展「开始执行」→ 完成打招呼 → 日报 `greeted=1`；模拟 captcha DOM 时熔断且队列仍可在解除后继续。

- [ ] **Step 5: Commit** — 跳过

---

### Task 12: 端到端说明书与烟雾脚本

**Files:**
- Modify: `README.md`
- Create: `scripts/smoke_api.sh`

**Interfaces:**
- Consumes: 全部
- Produces: 无 Key/无 Boss 时也能验证 API 闭环

- [ ] **Step 1: 写 `scripts/smoke_api.sh`**

用 curl：healthz → PUT config → POST ingest（纯文本 JD）→ GET pending → confirm → next → result → report。  
（需 server 以 fake ranker 或集成测试构建标签——若生产 binary 依赖真实 LLM，为 smoke 增加 `-llmfake` 或环境变量 `AIJIANLI_LLM_FAKE=1` 使 Rank 返回固定 80 分。本任务在 `cmd/server` 与 `match` 接入该开关。）

- [ ] **Step 2: README 写清完整人工路径**

1. `go run ./cmd/server`
2. 打开控制台设置简历与条件
3. Chrome 加载扩展
4. Boss 登录 → 采集 → 确认 → 执行
5. 风控处理与解除熔断

- [ ] **Step 3: 跑 smoke**

```bash
chmod +x scripts/smoke_api.sh
AIJIANLI_LLM_FAKE=1 go run ./cmd/server &
./scripts/smoke_api.sh
```

Expected: 脚本 exit 0。

- [ ] **Step 4: Commit** — 跳过

---

## Spec Coverage Checklist

| Spec 要求 | Task |
|-----------|------|
| 简历上传与摘要 | 3, 7, 8 |
| 筛选条件 / 模板 / 上限 | 2, 7, 8 |
| 扩展采集 | 9, 10 |
| 规则 + LLM 匹配 | 4, 5 |
| 网页确认闸门 | 7, 8 |
| 开聊 + 模板招呼 | 11 |
| 限速 / 熔断 / 不丢队列 | 6, 7, 11 |
| 日报 | 2, 7, 8 |
| 本机 8787、不存 Boss 密码 | 1, 7, 9 |
| 非目标（猎聘/多轮/破解验证码） | 不实现 |

---

## Self-Review Notes

- 已消除「语言待定」：Go + MV3 + 静态 Web。
- `POST /api/circuit/open` 在 Task 10 补齐，供采集期熔断。
- `AIJIANLI_LLM_FAKE=1` 在 Task 12 接入，保证无 Key 可测。
- Boss DOM 选择器随站点改版会变：集中常量 + `selector_missing` 熔断，不在计划中写死不稳定 CSS 长串；实现时以详情页实际 DOM 为准并注释更新日期。
