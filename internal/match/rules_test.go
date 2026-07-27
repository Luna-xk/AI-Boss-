package match_test

import (
	"testing"

	"aijianli/internal/match"
	"aijianli/internal/model"
)

func baseCfg() model.SearchConfig {
	return model.SearchConfig{
		Cities:    []string{"北京"},
		Keywords:  []string{"Go"},
		SalaryMin: 20,
		SalaryMax: 40,
		MinScore:  70,
	}
}

func baseJob() model.Job {
	return model.Job{
		Title:     "Go 开发",
		City:      "北京",
		Company:   "某科技",
		SalaryMin: 25,
		SalaryMax: 35,
		JD:        "Go Kafka",
	}
}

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

func TestRuleFilterExcludeCompany(t *testing.T) {
	cfg := baseCfg()
	cfg.ExcludeCompanies = []string{"黑名单公司"}
	job := baseJob()
	job.Company = "黑名单公司分部"
	ok, reason := match.RuleFilter(job, cfg)
	if ok {
		t.Fatalf("want reject company, got pass")
	}
	if reason == "" {
		t.Fatal("want non-empty reason")
	}
}

func TestRuleFilterExcludeKeyword(t *testing.T) {
	cfg := baseCfg()
	cfg.ExcludeKeywords = []string{"外包"}
	job := baseJob()
	job.JD = "Go Kafka 外包项目"
	ok, reason := match.RuleFilter(job, cfg)
	if ok {
		t.Fatalf("want reject exclude keyword, got pass")
	}
	if reason == "" {
		t.Fatal("want non-empty reason")
	}
}

func TestRuleFilterSalaryNoOverlap(t *testing.T) {
	cfg := baseCfg()
	job := baseJob()
	job.SalaryMin = 50
	job.SalaryMax = 60
	ok, reason := match.RuleFilter(job, cfg)
	if ok {
		t.Fatalf("want reject salary, got pass")
	}
	if reason == "" {
		t.Fatal("want non-empty reason")
	}
}

func TestRuleFilterSalaryZeroSkips(t *testing.T) {
	cfg := baseCfg()
	job := baseJob()
	job.SalaryMin = 0
	job.SalaryMax = 0
	ok, reason := match.RuleFilter(job, cfg)
	if !ok {
		t.Fatalf("want pass when salary unparsed, got %s", reason)
	}
}

func TestRuleFilterKeywordMiss(t *testing.T) {
	cfg := baseCfg()
	job := baseJob()
	job.Title = "Java 开发"
	job.JD = "Spring Boot"
	ok, reason := match.RuleFilter(job, cfg)
	if ok {
		t.Fatalf("want reject keyword miss, got pass")
	}
	if reason == "" {
		t.Fatal("want non-empty reason")
	}
}

func TestRuleFilterAllowRemote(t *testing.T) {
	cfg := baseCfg()
	cfg.AllowRemote = true
	job := baseJob()
	job.City = "远程办公"
	ok, reason := match.RuleFilter(job, cfg)
	if !ok {
		t.Fatalf("want pass remote, got %s", reason)
	}
}

func TestRuleFilterRemoteInTitle(t *testing.T) {
	cfg := baseCfg()
	cfg.AllowRemote = true
	job := baseJob()
	job.City = ""
	job.Title = "Go 远程开发"
	ok, reason := match.RuleFilter(job, cfg)
	if !ok {
		t.Fatalf("want pass remote-in-title, got %s", reason)
	}
}

func TestRuleFilterHourlyRejected(t *testing.T) {
	cfg := baseCfg()
	job := baseJob()
	job.SalaryText = "20-50元/时"
	job.SalaryMin = 20
	job.SalaryMax = 50
	ok, reason := match.RuleFilter(job, cfg)
	if ok {
		t.Fatal("want reject hourly")
	}
	if reason != "salary_hourly" {
		t.Fatalf("reason=%q", reason)
	}
}

func TestRuleFilterEmptyCityRejected(t *testing.T) {
	cfg := baseCfg()
	cfg.Cities = []string{"北京"}
	job := baseJob()
	job.City = ""
	ok, reason := match.RuleFilter(job, cfg)
	if ok {
		t.Fatal("want reject empty city when Cities is set")
	}
	if reason != "city" {
		t.Fatalf("want reason city, got %q", reason)
	}
}

func TestRuleFilterKeywordCaseInsensitive(t *testing.T) {
	cfg := baseCfg()
	cfg.Keywords = []string{"go"}
	job := baseJob()
	job.Title = "GO 后端"
	job.JD = "KAFKA"
	ok, reason := match.RuleFilter(job, cfg)
	if !ok {
		t.Fatalf("want pass case-insensitive keyword, got %s", reason)
	}
}

func TestRuleFilterYearsTooHigh(t *testing.T) {
	cfg := baseCfg()
	cfg.YearsMax = 3
	job := baseJob()
	job.JD = "Go Kafka，要求 5 年经验"
	ok, reason := match.RuleFilter(job, cfg)
	if ok {
		t.Fatalf("want reject years, got pass")
	}
	if reason == "" {
		t.Fatal("want non-empty reason")
	}
}

func TestRuleFilterYearsWithinTolerance(t *testing.T) {
	cfg := baseCfg()
	cfg.YearsMax = 3
	job := baseJob()
	// N=4 <= YearsMax+1=4 → pass
	job.JD = "Go Kafka，要求 4 年经验"
	ok, reason := match.RuleFilter(job, cfg)
	if !ok {
		t.Fatalf("want pass years within tolerance, got %s", reason)
	}
}
