package match

import (
	"fmt"
	"regexp"
	"strconv"
	"strings"

	"aijianli/internal/model"
)

var yearsReqRE = regexp.MustCompile(`要求\s*(\d+)\s*年`)

// RuleFilter applies hard rules before LLM ranking.
// Matching is case-insensitive. Returns (false, reason) on first failure.
func RuleFilter(job model.Job, cfg model.SearchConfig) (passed bool, reason string) {
	if !cityOK(job.City, cfg) {
		return false, "city"
	}
	if hit, word := containsAny(job.Company, cfg.ExcludeCompanies); hit {
		return false, fmt.Sprintf("exclude_company:%s", word)
	}
	haystack := job.Title + "\n" + job.JD
	if hit, word := containsAny(haystack, cfg.ExcludeKeywords); hit {
		return false, fmt.Sprintf("exclude_keyword:%s", word)
	}
	if !salaryOK(job, cfg) {
		return false, "salary"
	}
	if len(cfg.Keywords) > 0 {
		if hit, _ := containsAny(haystack, cfg.Keywords); !hit {
			return false, "keyword"
		}
	}
	if !yearsOK(job.JD, cfg.YearsMax) {
		return false, "years"
	}
	return true, ""
}

func cityOK(city string, cfg model.SearchConfig) bool {
	cityLower := strings.ToLower(strings.TrimSpace(city))
	if cfg.AllowRemote && (strings.Contains(cityLower, "远程") || strings.Contains(cityLower, "remote")) {
		return true
	}
	if len(cfg.Cities) == 0 {
		return true
	}
	// 「全国」表示不限制城市
	for _, c := range cfg.Cities {
		if strings.TrimSpace(c) == "全国" {
			return true
		}
	}
	// Empty job city must not pass when Cities is set: strings.Contains("北京","") is true.
	if cityLower == "" {
		// Remote-friendly titles often leave city blank on list cards
		if cfg.AllowRemote {
			return true
		}
		return false
	}
	for _, c := range cfg.Cities {
		c = strings.TrimSpace(c)
		if c == "" || c == "全国" {
			continue
		}
		cl := strings.ToLower(c)
		// Exact or job city contains config city (job⊇config); no reverse contains.
		if cityLower == cl || strings.Contains(cityLower, cl) {
			return true
		}
	}
	return false
}

func salaryOK(job model.Job, cfg model.SearchConfig) bool {
	if job.SalaryMin == 0 && job.SalaryMax == 0 {
		return true // unparsed → let LLM decide
	}
	if cfg.SalaryMin == 0 && cfg.SalaryMax == 0 {
		return true
	}
	// Ranges [a,b] and [c,d] overlap iff a <= d && c <= b.
	jobMin, jobMax := job.SalaryMin, job.SalaryMax
	if jobMax == 0 {
		jobMax = jobMin
	}
	cfgMin, cfgMax := cfg.SalaryMin, cfg.SalaryMax
	if cfgMax == 0 {
		cfgMax = cfgMin
	}
	return jobMin <= cfgMax && cfgMin <= jobMax
}

func yearsOK(jd string, yearsMax int) bool {
	if yearsMax <= 0 {
		return true
	}
	m := yearsReqRE.FindStringSubmatch(jd)
	if m == nil {
		return true
	}
	n, err := strconv.Atoi(m[1])
	if err != nil {
		return true
	}
	return n <= yearsMax+1
}

func containsAny(text string, needles []string) (bool, string) {
	lower := strings.ToLower(text)
	for _, n := range needles {
		n = strings.TrimSpace(n)
		if n == "" {
			continue
		}
		if strings.Contains(lower, strings.ToLower(n)) {
			return true, n
		}
	}
	return false, ""
}
