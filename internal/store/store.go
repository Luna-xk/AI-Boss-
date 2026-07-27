package store

import (
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"aijianli/internal/model"

	_ "modernc.org/sqlite"
)

var ErrNotFound = errors.New("not found")

type Store struct {
	db *sql.DB
}

func Open(path string) (*Store, error) {
	if dir := filepath.Dir(path); dir != "." && dir != "" {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			return nil, fmt.Errorf("mkdir store dir: %w", err)
		}
	}
	db, err := sql.Open("sqlite", path)
	if err != nil {
		return nil, err
	}
	db.SetMaxOpenConns(1)
	if _, err := db.Exec(`PRAGMA foreign_keys = ON`); err != nil {
		_ = db.Close()
		return nil, err
	}
	return &Store{db: db}, nil
}

func (s *Store) Close() error {
	if s == nil || s.db == nil {
		return nil
	}
	return s.db.Close()
}

func (s *Store) Migrate() error {
	const schema = `
CREATE TABLE IF NOT EXISTS profiles (
	id INTEGER PRIMARY KEY,
	raw_path TEXT NOT NULL DEFAULT '',
	raw_text TEXT NOT NULL DEFAULT '',
	summary TEXT NOT NULL DEFAULT '',
	updated_at TEXT NOT NULL
);

CREATE TABLE IF NOT EXISTS search_configs (
	id INTEGER PRIMARY KEY CHECK (id = 1),
	cities TEXT NOT NULL DEFAULT '[]',
	salary_min INTEGER NOT NULL DEFAULT 0,
	salary_max INTEGER NOT NULL DEFAULT 0,
	keywords TEXT NOT NULL DEFAULT '[]',
	exclude_keywords TEXT NOT NULL DEFAULT '[]',
	exclude_companies TEXT NOT NULL DEFAULT '[]',
	min_score INTEGER NOT NULL DEFAULT 70,
	daily_collect_max INTEGER NOT NULL DEFAULT 50,
	daily_apply_max INTEGER NOT NULL DEFAULT 20,
	interval_min_sec INTEGER NOT NULL DEFAULT 8,
	interval_max_sec INTEGER NOT NULL DEFAULT 25,
	burst_limit INTEGER NOT NULL DEFAULT 10,
	greeting_template TEXT NOT NULL DEFAULT '',
	allow_remote INTEGER NOT NULL DEFAULT 0,
	years_max INTEGER NOT NULL DEFAULT 0,
	dedup_days INTEGER NOT NULL DEFAULT 14
);

CREATE TABLE IF NOT EXISTS jobs (
	id INTEGER PRIMARY KEY AUTOINCREMENT,
	platform_id TEXT NOT NULL UNIQUE,
	title TEXT NOT NULL DEFAULT '',
	company TEXT NOT NULL DEFAULT '',
	salary_text TEXT NOT NULL DEFAULT '',
	salary_min INTEGER NOT NULL DEFAULT 0,
	salary_max INTEGER NOT NULL DEFAULT 0,
	city TEXT NOT NULL DEFAULT '',
	jd TEXT NOT NULL DEFAULT '',
	url TEXT NOT NULL DEFAULT '',
	collected_at TEXT NOT NULL
);

CREATE TABLE IF NOT EXISTS match_results (
	id INTEGER PRIMARY KEY AUTOINCREMENT,
	job_id INTEGER NOT NULL,
	rule_passed INTEGER NOT NULL DEFAULT 0,
	rule_fail_reason TEXT NOT NULL DEFAULT '',
	score INTEGER NOT NULL DEFAULT 0,
	pros TEXT NOT NULL DEFAULT '[]',
	risks TEXT NOT NULL DEFAULT '[]',
	status TEXT NOT NULL,
	updated_at TEXT NOT NULL,
	FOREIGN KEY (job_id) REFERENCES jobs(id)
);

CREATE TABLE IF NOT EXISTS action_logs (
	id INTEGER PRIMARY KEY AUTOINCREMENT,
	job_id INTEGER NOT NULL DEFAULT 0,
	action TEXT NOT NULL,
	ok INTEGER NOT NULL DEFAULT 0,
	error_code TEXT NOT NULL DEFAULT '',
	message TEXT NOT NULL DEFAULT '',
	created_at TEXT NOT NULL
);
`
	if _, err := s.db.Exec(schema); err != nil {
		return err
	}
	def := defaultConfig()
	_, err := s.db.Exec(`
INSERT OR IGNORE INTO search_configs (
	id, cities, salary_min, salary_max, keywords, exclude_keywords, exclude_companies,
	min_score, daily_collect_max, daily_apply_max, interval_min_sec, interval_max_sec,
	burst_limit, greeting_template, allow_remote, years_max, dedup_days
) VALUES (1, '[]', 0, 0, '[]', '[]', '[]', ?, ?, ?, ?, ?, ?, '', 0, 0, ?)`,
		def.MinScore, def.DailyCollectMax, def.DailyApplyMax,
		def.IntervalMinSec, def.IntervalMaxSec, def.BurstLimit, def.DedupDays,
	)
	return err
}

func defaultConfig() model.SearchConfig {
	return model.SearchConfig{
		ID:              1,
		Cities:          []string{},
		Keywords:        []string{},
		ExcludeKeywords: []string{},
		ExcludeCompanies: []string{},
		MinScore:        70,
		DailyCollectMax: 50,
		DailyApplyMax:   20,
		IntervalMinSec:  8,
		IntervalMaxSec:  25,
		BurstLimit:      10,
		DedupDays:       14,
	}
}

func (s *Store) UpsertProfile(p model.Profile) (model.Profile, error) {
	if p.ID == 0 {
		p.ID = 1
	}
	if p.UpdatedAt.IsZero() {
		p.UpdatedAt = time.Now().UTC()
	}
	_, err := s.db.Exec(`
INSERT INTO profiles (id, raw_path, raw_text, summary, updated_at)
VALUES (?, ?, ?, ?, ?)
ON CONFLICT(id) DO UPDATE SET
	raw_path=excluded.raw_path,
	raw_text=excluded.raw_text,
	summary=excluded.summary,
	updated_at=excluded.updated_at`,
		p.ID, p.RawPath, p.RawText, p.Summary, p.UpdatedAt.UTC().Format(time.RFC3339Nano),
	)
	if err != nil {
		return model.Profile{}, err
	}
	return s.GetProfile()
}

func (s *Store) GetProfile() (model.Profile, error) {
	var p model.Profile
	var updated string
	err := s.db.QueryRow(`SELECT id, raw_path, raw_text, summary, updated_at FROM profiles WHERE id=1`).
		Scan(&p.ID, &p.RawPath, &p.RawText, &p.Summary, &updated)
	if errors.Is(err, sql.ErrNoRows) {
		return model.Profile{}, ErrNotFound
	}
	if err != nil {
		return model.Profile{}, err
	}
	p.UpdatedAt, _ = time.Parse(time.RFC3339Nano, updated)
	return p, nil
}

func (s *Store) UpsertConfig(c model.SearchConfig) (model.SearchConfig, error) {
	c.ID = 1
	cities, err := marshalStrings(c.Cities)
	if err != nil {
		return model.SearchConfig{}, err
	}
	keywords, err := marshalStrings(c.Keywords)
	if err != nil {
		return model.SearchConfig{}, err
	}
	excludeKeywords, err := marshalStrings(c.ExcludeKeywords)
	if err != nil {
		return model.SearchConfig{}, err
	}
	excludeCompanies, err := marshalStrings(c.ExcludeCompanies)
	if err != nil {
		return model.SearchConfig{}, err
	}
	_, err = s.db.Exec(`
INSERT INTO search_configs (
	id, cities, salary_min, salary_max, keywords, exclude_keywords, exclude_companies,
	min_score, daily_collect_max, daily_apply_max, interval_min_sec, interval_max_sec,
	burst_limit, greeting_template, allow_remote, years_max, dedup_days
) VALUES (1, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
ON CONFLICT(id) DO UPDATE SET
	cities=excluded.cities,
	salary_min=excluded.salary_min,
	salary_max=excluded.salary_max,
	keywords=excluded.keywords,
	exclude_keywords=excluded.exclude_keywords,
	exclude_companies=excluded.exclude_companies,
	min_score=excluded.min_score,
	daily_collect_max=excluded.daily_collect_max,
	daily_apply_max=excluded.daily_apply_max,
	interval_min_sec=excluded.interval_min_sec,
	interval_max_sec=excluded.interval_max_sec,
	burst_limit=excluded.burst_limit,
	greeting_template=excluded.greeting_template,
	allow_remote=excluded.allow_remote,
	years_max=excluded.years_max,
	dedup_days=excluded.dedup_days`,
		cities, c.SalaryMin, c.SalaryMax, keywords, excludeKeywords, excludeCompanies,
		c.MinScore, c.DailyCollectMax, c.DailyApplyMax, c.IntervalMinSec, c.IntervalMaxSec,
		c.BurstLimit, c.GreetingTemplate, boolToInt(c.AllowRemote), c.YearsMax, c.DedupDays,
	)
	if err != nil {
		return model.SearchConfig{}, err
	}
	return s.GetConfig()
}

func (s *Store) GetConfig() (model.SearchConfig, error) {
	var c model.SearchConfig
	var cities, keywords, excludeKeywords, excludeCompanies string
	var allowRemote int
	err := s.db.QueryRow(`
SELECT id, cities, salary_min, salary_max, keywords, exclude_keywords, exclude_companies,
	min_score, daily_collect_max, daily_apply_max, interval_min_sec, interval_max_sec,
	burst_limit, greeting_template, allow_remote, years_max, dedup_days
FROM search_configs WHERE id=1`).Scan(
		&c.ID, &cities, &c.SalaryMin, &c.SalaryMax, &keywords, &excludeKeywords, &excludeCompanies,
		&c.MinScore, &c.DailyCollectMax, &c.DailyApplyMax, &c.IntervalMinSec, &c.IntervalMaxSec,
		&c.BurstLimit, &c.GreetingTemplate, &allowRemote, &c.YearsMax, &c.DedupDays,
	)
	if errors.Is(err, sql.ErrNoRows) {
		return defaultConfig(), nil
	}
	if err != nil {
		return model.SearchConfig{}, err
	}
	c.Cities, err = unmarshalStrings(cities)
	if err != nil {
		return model.SearchConfig{}, err
	}
	c.Keywords, err = unmarshalStrings(keywords)
	if err != nil {
		return model.SearchConfig{}, err
	}
	c.ExcludeKeywords, err = unmarshalStrings(excludeKeywords)
	if err != nil {
		return model.SearchConfig{}, err
	}
	c.ExcludeCompanies, err = unmarshalStrings(excludeCompanies)
	if err != nil {
		return model.SearchConfig{}, err
	}
	c.AllowRemote = allowRemote != 0
	return c, nil
}

func (s *Store) UpsertJob(j model.Job) (model.Job, bool, error) {
	if j.CollectedAt.IsZero() {
		j.CollectedAt = time.Now().UTC()
	}
	_, err := s.GetJobByPlatformID(j.PlatformID)
	if err == nil {
		_, err = s.db.Exec(`
UPDATE jobs SET title=?, company=?, salary_text=?, salary_min=?, salary_max=?,
	city=?, jd=?, url=? WHERE platform_id=?`,
			j.Title, j.Company, j.SalaryText, j.SalaryMin, j.SalaryMax,
			j.City, j.JD, j.URL, j.PlatformID,
		)
		if err != nil {
			return model.Job{}, false, err
		}
		updated, err := s.GetJobByPlatformID(j.PlatformID)
		if err != nil {
			return model.Job{}, false, err
		}
		return updated, false, nil
	}
	if !errors.Is(err, ErrNotFound) {
		return model.Job{}, false, err
	}
	res, err := s.db.Exec(`
INSERT INTO jobs (platform_id, title, company, salary_text, salary_min, salary_max, city, jd, url, collected_at)
VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		j.PlatformID, j.Title, j.Company, j.SalaryText, j.SalaryMin, j.SalaryMax,
		j.City, j.JD, j.URL, j.CollectedAt.UTC().Format(time.RFC3339Nano),
	)
	if err != nil {
		return model.Job{}, false, err
	}
	id, err := res.LastInsertId()
	if err != nil {
		return model.Job{}, false, err
	}
	j.ID = id
	return j, true, nil
}

func (s *Store) GetJobByPlatformID(id string) (model.Job, error) {
	var j model.Job
	var collected string
	err := s.db.QueryRow(`
SELECT id, platform_id, title, company, salary_text, salary_min, salary_max, city, jd, url, collected_at
FROM jobs WHERE platform_id=?`, id).Scan(
		&j.ID, &j.PlatformID, &j.Title, &j.Company, &j.SalaryText, &j.SalaryMin, &j.SalaryMax,
		&j.City, &j.JD, &j.URL, &collected,
	)
	if errors.Is(err, sql.ErrNoRows) {
		return model.Job{}, ErrNotFound
	}
	if err != nil {
		return model.Job{}, err
	}
	j.CollectedAt, _ = time.Parse(time.RFC3339Nano, collected)
	return j, nil
}

func (s *Store) SaveMatch(m model.MatchResult) (model.MatchResult, error) {
	if m.UpdatedAt.IsZero() {
		m.UpdatedAt = time.Now().UTC()
	}
	pros, err := marshalStrings(m.Pros)
	if err != nil {
		return model.MatchResult{}, err
	}
	risks, err := marshalStrings(m.Risks)
	if err != nil {
		return model.MatchResult{}, err
	}
	if m.ID == 0 {
		// Upsert by job_id: avoid duplicate active rows after dedup window expires.
		var existingID int64
		err := s.db.QueryRow(`SELECT id FROM match_results WHERE job_id=? ORDER BY id DESC LIMIT 1`, m.JobID).Scan(&existingID)
		if err == nil {
			m.ID = existingID
		} else if !errors.Is(err, sql.ErrNoRows) {
			return model.MatchResult{}, err
		}
	}
	if m.ID == 0 {
		res, err := s.db.Exec(`
INSERT INTO match_results (job_id, rule_passed, rule_fail_reason, score, pros, risks, status, updated_at)
VALUES (?, ?, ?, ?, ?, ?, ?, ?)`,
			m.JobID, boolToInt(m.RulePassed), m.RuleFailReason, m.Score, pros, risks, string(m.Status),
			m.UpdatedAt.UTC().Format(time.RFC3339Nano),
		)
		if err != nil {
			return model.MatchResult{}, err
		}
		id, err := res.LastInsertId()
		if err != nil {
			return model.MatchResult{}, err
		}
		m.ID = id
		return m, nil
	}
	_, err = s.db.Exec(`
UPDATE match_results SET job_id=?, rule_passed=?, rule_fail_reason=?, score=?, pros=?, risks=?, status=?, updated_at=?
WHERE id=?`,
		m.JobID, boolToInt(m.RulePassed), m.RuleFailReason, m.Score, pros, risks, string(m.Status),
		m.UpdatedAt.UTC().Format(time.RFC3339Nano), m.ID,
	)
	if err != nil {
		return model.MatchResult{}, err
	}
	return m, nil
}

func (s *Store) ListMatches(status model.JobStatus) ([]model.MatchResult, error) {
	rows, err := s.db.Query(`
SELECT m.id, m.job_id, m.rule_passed, m.rule_fail_reason, m.score, m.pros, m.risks, m.status, m.updated_at,
	j.id, j.platform_id, j.title, j.company, j.salary_text, j.salary_min, j.salary_max, j.city, j.jd, j.url, j.collected_at
FROM match_results m
JOIN jobs j ON j.id = m.job_id
WHERE m.status=?
ORDER BY m.updated_at DESC, m.id DESC`, string(status))
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var out []model.MatchResult
	for rows.Next() {
		m, err := scanMatchWithJob(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, m)
	}
	return out, rows.Err()
}

func (s *Store) UpdateMatchStatus(ids []int64, from, to model.JobStatus) (int64, error) {
	if len(ids) == 0 {
		return 0, nil
	}
	placeholders := make([]string, len(ids))
	args := make([]any, 0, len(ids)+3)
	args = append(args, string(to), time.Now().UTC().Format(time.RFC3339Nano), string(from))
	for i, id := range ids {
		placeholders[i] = "?"
		args = append(args, id)
	}
	q := fmt.Sprintf(`
UPDATE match_results SET status=?, updated_at=?
WHERE status=? AND id IN (%s)`, strings.Join(placeholders, ","))
	res, err := s.db.Exec(q, args...)
	if err != nil {
		return 0, err
	}
	return res.RowsAffected()
}

func (s *Store) ClaimNextConfirmed() (model.MatchResult, error) {
	tx, err := s.db.Begin()
	if err != nil {
		return model.MatchResult{}, err
	}
	defer func() { _ = tx.Rollback() }()

	var m model.MatchResult
	var pros, risks, updated string
	var rulePassed int
	err = tx.QueryRow(`
SELECT id, job_id, rule_passed, rule_fail_reason, score, pros, risks, status, updated_at
FROM match_results
WHERE status=?
ORDER BY updated_at ASC, id ASC
LIMIT 1`, string(model.StatusConfirmed)).Scan(
		&m.ID, &m.JobID, &rulePassed, &m.RuleFailReason, &m.Score, &pros, &risks, &m.Status, &updated,
	)
	if errors.Is(err, sql.ErrNoRows) {
		return model.MatchResult{}, ErrNotFound
	}
	if err != nil {
		return model.MatchResult{}, err
	}
	m.RulePassed = rulePassed != 0
	m.Pros, err = unmarshalStrings(pros)
	if err != nil {
		return model.MatchResult{}, err
	}
	m.Risks, err = unmarshalStrings(risks)
	if err != nil {
		return model.MatchResult{}, err
	}
	m.UpdatedAt = time.Now().UTC()
	m.Status = model.StatusExecuting

	res, err := tx.Exec(`UPDATE match_results SET status=?, updated_at=? WHERE id=? AND status=?`,
		string(model.StatusExecuting), m.UpdatedAt.Format(time.RFC3339Nano), m.ID, string(model.StatusConfirmed))
	if err != nil {
		return model.MatchResult{}, err
	}
	n, err := res.RowsAffected()
	if err != nil {
		return model.MatchResult{}, err
	}
	if n == 0 {
		return model.MatchResult{}, ErrNotFound
	}

	job, err := s.getJobByIDTx(tx, m.JobID)
	if err != nil {
		return model.MatchResult{}, err
	}
	m.Job = &job
	if err := tx.Commit(); err != nil {
		return model.MatchResult{}, err
	}
	return m, nil
}

func (s *Store) getJobByIDTx(tx *sql.Tx, id int64) (model.Job, error) {
	var j model.Job
	var collected string
	err := tx.QueryRow(`
SELECT id, platform_id, title, company, salary_text, salary_min, salary_max, city, jd, url, collected_at
FROM jobs WHERE id=?`, id).Scan(
		&j.ID, &j.PlatformID, &j.Title, &j.Company, &j.SalaryText, &j.SalaryMin, &j.SalaryMax,
		&j.City, &j.JD, &j.URL, &collected,
	)
	if errors.Is(err, sql.ErrNoRows) {
		return model.Job{}, ErrNotFound
	}
	if err != nil {
		return model.Job{}, err
	}
	j.CollectedAt, _ = time.Parse(time.RFC3339Nano, collected)
	return j, nil
}

func (s *Store) AddLog(l model.ActionLog) error {
	if l.CreatedAt.IsZero() {
		l.CreatedAt = time.Now().UTC()
	}
	_, err := s.db.Exec(`
INSERT INTO action_logs (job_id, action, ok, error_code, message, created_at)
VALUES (?, ?, ?, ?, ?, ?)`,
		l.JobID, l.Action, boolToInt(l.OK), l.ErrorCode, l.Message, l.CreatedAt.UTC().Format(time.RFC3339Nano),
	)
	return err
}

func (s *Store) DailyReport(day string) (model.DailyReport, error) {
	if day == "" {
		day = time.Now().UTC().Format("2006-01-02")
	}
	rep := model.DailyReport{Date: day}

	err := s.db.QueryRow(`
SELECT COUNT(*) FROM jobs WHERE substr(collected_at, 1, 10)=?`, day).Scan(&rep.Collected)
	if err != nil {
		return model.DailyReport{}, err
	}

	countStatus := func(status model.JobStatus) (int, error) {
		var n int
		err := s.db.QueryRow(`
SELECT COUNT(*) FROM match_results
WHERE status=? AND substr(updated_at, 1, 10)=?`, string(status), day).Scan(&n)
		return n, err
	}

	rep.PendingConfirm, err = countStatus(model.StatusPendingConfirm)
	if err != nil {
		return model.DailyReport{}, err
	}
	rep.Confirmed, err = countStatus(model.StatusConfirmed)
	if err != nil {
		return model.DailyReport{}, err
	}
	rep.Greeted, err = countStatus(model.StatusGreeted)
	if err != nil {
		return model.DailyReport{}, err
	}
	rep.Failed, err = countStatus(model.StatusFailed)
	if err != nil {
		return model.DailyReport{}, err
	}
	rep.Skipped, err = countStatus(model.StatusSkipped)
	if err != nil {
		return model.DailyReport{}, err
	}

	err = s.db.QueryRow(`
SELECT COUNT(*) FROM match_results
WHERE rule_passed=0 AND substr(updated_at, 1, 10)=?`, day).Scan(&rep.RuleRejected)
	if err != nil {
		return model.DailyReport{}, err
	}
	return rep, nil
}

func (s *Store) CountActionsToday(action string) (int, error) {
	day := time.Now().UTC().Format("2006-01-02")
	var n int
	err := s.db.QueryRow(`
SELECT COUNT(*) FROM action_logs
WHERE action=? AND substr(created_at, 1, 10)=?`, action, day).Scan(&n)
	return n, err
}

// CountGreetedToday counts successful applies today (match_results status=greeted, UTC day).
func (s *Store) CountGreetedToday() (int, error) {
	day := time.Now().UTC().Format("2006-01-02")
	var n int
	err := s.db.QueryRow(`
SELECT COUNT(*) FROM match_results
WHERE status=? AND substr(updated_at, 1, 10)=?`, string(model.StatusGreeted), day).Scan(&n)
	return n, err
}

// ResetExecutingToConfirmed moves stuck executing rows back to confirmed for retry.
func (s *Store) ResetExecutingToConfirmed() (int64, error) {
	res, err := s.db.Exec(`
UPDATE match_results SET status=?, updated_at=?
WHERE status=?`,
		string(model.StatusConfirmed), time.Now().UTC().Format(time.RFC3339Nano), string(model.StatusExecuting),
	)
	if err != nil {
		return 0, err
	}
	return res.RowsAffected()
}

type rowScanner interface {
	Scan(dest ...any) error
}

func scanMatchWithJob(rs rowScanner) (model.MatchResult, error) {
	var m model.MatchResult
	var j model.Job
	var pros, risks, updated, collected string
	var rulePassed int
	err := rs.Scan(
		&m.ID, &m.JobID, &rulePassed, &m.RuleFailReason, &m.Score, &pros, &risks, &m.Status, &updated,
		&j.ID, &j.PlatformID, &j.Title, &j.Company, &j.SalaryText, &j.SalaryMin, &j.SalaryMax,
		&j.City, &j.JD, &j.URL, &collected,
	)
	if err != nil {
		return model.MatchResult{}, err
	}
	m.RulePassed = rulePassed != 0
	m.Pros, err = unmarshalStrings(pros)
	if err != nil {
		return model.MatchResult{}, err
	}
	m.Risks, err = unmarshalStrings(risks)
	if err != nil {
		return model.MatchResult{}, err
	}
	m.UpdatedAt, _ = time.Parse(time.RFC3339Nano, updated)
	j.CollectedAt, _ = time.Parse(time.RFC3339Nano, collected)
	m.Job = &j
	return m, nil
}

func marshalStrings(v []string) (string, error) {
	if v == nil {
		v = []string{}
	}
	b, err := json.Marshal(v)
	if err != nil {
		return "", err
	}
	return string(b), nil
}

func unmarshalStrings(s string) ([]string, error) {
	if s == "" {
		return []string{}, nil
	}
	var out []string
	if err := json.Unmarshal([]byte(s), &out); err != nil {
		return nil, err
	}
	if out == nil {
		out = []string{}
	}
	return out, nil
}

func boolToInt(v bool) int {
	if v {
		return 1
	}
	return 0
}
