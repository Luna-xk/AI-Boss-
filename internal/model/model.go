package model

import "time"

type JobStatus string

const (
	StatusCollected      JobStatus = "collected"       // 采集中/已入库未匹配完
	StatusPendingConfirm JobStatus = "pending_confirm" // 已匹配待确认
	StatusConfirmed      JobStatus = "confirmed"       // 已确认待执行
	StatusExecuting      JobStatus = "executing"
	StatusGreeted        JobStatus = "greeted" // 已打招呼
	StatusFailed         JobStatus = "failed"
	StatusSkipped        JobStatus = "skipped"
)

type Profile struct {
	ID        int64     `json:"id"`
	RawPath   string    `json:"raw_path"`
	RawText   string    `json:"raw_text"`
	Summary   string    `json:"summary"` // 结构化摘要（JSON 或纯文本）
	UpdatedAt time.Time `json:"updated_at"`
}

type SearchConfig struct {
	ID               int64    `json:"id"`
	Cities           []string `json:"cities"`
	SalaryMin        int      `json:"salary_min"` // K/月
	SalaryMax        int      `json:"salary_max"`
	Keywords         []string `json:"keywords"`
	ExcludeKeywords  []string `json:"exclude_keywords"`
	ExcludeCompanies []string `json:"exclude_companies"`
	MinScore         int      `json:"min_score"`
	DailyCollectMax  int      `json:"daily_collect_max"`
	DailyApplyMax    int      `json:"daily_apply_max"`
	IntervalMinSec   int      `json:"interval_min_sec"`
	IntervalMaxSec   int      `json:"interval_max_sec"`
	BurstLimit       int      `json:"burst_limit"`
	GreetingTemplate string   `json:"greeting_template"`
	AllowRemote      bool     `json:"allow_remote"`
	YearsMax         int      `json:"years_max"` // 0=不限
	DedupDays        int      `json:"dedup_days"`
}

type Job struct {
	ID          int64     `json:"id"`
	PlatformID  string    `json:"platform_id"`
	Title       string    `json:"title"`
	Company     string    `json:"company"`
	SalaryText  string    `json:"salary_text"`
	SalaryMin   int       `json:"salary_min"`
	SalaryMax   int       `json:"salary_max"`
	City        string    `json:"city"`
	JD          string    `json:"jd"`
	URL         string    `json:"url"`
	CollectedAt time.Time `json:"collected_at"`
}

type MatchResult struct {
	ID             int64     `json:"id"`
	JobID          int64     `json:"job_id"`
	RulePassed     bool      `json:"rule_passed"`
	RuleFailReason string    `json:"rule_fail_reason,omitempty"`
	Score          int       `json:"score"`
	Pros           []string  `json:"pros"`
	Risks          []string  `json:"risks"`
	Status         JobStatus `json:"status"`
	UpdatedAt      time.Time `json:"updated_at"`
	Job            *Job      `json:"job,omitempty"`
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
