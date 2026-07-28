package match

import (
	"fmt"
	"regexp"
	"strconv"
	"strings"

	"aijianli/internal/model"
)

var yearsReqRE = regexp.MustCompile(`要求\s*(\d+)\s*年`)

// RuleFilter applies hard rules before LLM/heuristic ranking.
// Matching is case-insensitive. Returns (false, reason) on first failure.
func RuleFilter(job model.Job, cfg model.SearchConfig) (passed bool, reason string) {
	if !cityOK(job, cfg) {
		return false, "city"
	}
	if hit, word := containsAny(job.Company, cfg.ExcludeCompanies); hit {
		return false, fmt.Sprintf("exclude_company:%s", word)
	}
	haystack := job.Title + "\n" + job.JD
	if hit, word := containsAny(haystack, cfg.ExcludeKeywords); hit {
		return false, fmt.Sprintf("exclude_keyword:%s", word)
	}
	if hourlySalary(job.SalaryText) {
		return false, "salary_hourly"
	}
	if !salaryOK(job, cfg) {
		return false, "salary"
	}
	if len(cfg.Keywords) > 0 {
		keys := expandKeywords(cfg.Keywords)
		// Prefer title match; list cards often have weak JD
		if hit, _ := containsAny(job.Title, keys); !hit {
			if hit2, _ := containsAny(haystack, keys); !hit2 {
				return false, "keyword"
			}
		}
	}
	if !yearsOK(job.JD, cfg.YearsMax) {
		return false, "years"
	}
	return true, ""
}

func hourlySalary(salaryText string) bool {
	s := strings.ToLower(salaryText)
	return strings.Contains(s, "元/时") || strings.Contains(s, "/时") || strings.Contains(s, "时薪")
}

func expandKeywords(keys []string) []string {
	var out []string
	for _, k := range keys {
		k = strings.TrimSpace(k)
		if k == "" {
			continue
		}
		out = append(out, k)
		lk := strings.ToLower(k)
		switch lk {
		case "golang":
			out = append(out, "go")
		case "go":
			out = append(out, "golang")
		case "后端":
			out = append(out, "backend", "服务端")
		case "backend":
			out = append(out, "后端")
		case "区块链":
			out = append(out, "blockchain", "web3", "智能合约")
		case "blockchain":
			out = append(out, "区块链", "web3")
		case "web3":
			out = append(out, "区块链", "blockchain")
		}
	}
	return out
}

func cityOK(job model.Job, cfg model.SearchConfig) bool {
	cityLower := strings.ToLower(strings.TrimSpace(job.City))
	remoteHay := strings.ToLower(job.Title + "\n" + job.City + "\n" + job.JD)
	remote := strings.Contains(remoteHay, "远程") || strings.Contains(remoteHay, "remote") || strings.Contains(remoteHay, "居家")
	if cfg.AllowRemote && remote {
		return true
	}
	if len(cfg.Cities) == 0 {
		return true
	}
	for _, c := range cfg.Cities {
		if strings.TrimSpace(c) == "全国" {
			return true
		}
	}
	if cityLower == "" {
		return false
	}
	for _, c := range cfg.Cities {
		c = strings.TrimSpace(c)
		if c == "" || c == "全国" {
			continue
		}
		cl := strings.ToLower(c)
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
