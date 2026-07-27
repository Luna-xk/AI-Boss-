package match

import (
	"context"
	"encoding/json"
	"strings"
	"unicode"

	"aijianli/internal/model"
)

// HeuristicRanker scores jobs from settings keywords + resume summary overlap.
// Used when no LLM API key is configured.
type HeuristicRanker struct{}

func (HeuristicRanker) Rank(ctx context.Context, summary string, job model.Job) (int, []string, []string, error) {
	_ = ctx
	title := strings.ToLower(job.Title)
	jd := strings.ToLower(job.JD)
	hay := title + "\n" + jd

	var pros, risks []string
	score := 0

	// Title quality: tech role signals
	techHits := countHits(hay, []string{"golang", "go", "后端", "backend", "java", "python", "rust", "c++", "区块链", "blockchain", "智能合约", "web3"})
	if techHits > 0 {
		score += min(30, techHits*10)
		pros = append(pros, "标题/JD 含技术关键词")
	} else {
		risks = append(risks, "未见明确技术栈关键词")
	}

	// Resume token overlap (skills / highlights)
	resumeTokens := resumeTokens(summary)
	overlap := 0
	for _, tok := range resumeTokens {
		if len(tok) < 2 {
			continue
		}
		if strings.Contains(hay, tok) {
			overlap++
		}
	}
	if overlap > 0 {
		score += min(40, overlap*8)
		pros = append(pros, "与简历技能有重合")
	} else if len(resumeTokens) > 0 {
		risks = append(risks, "与简历摘要重合度低")
		score -= 15
	} else {
		risks = append(risks, "无简历摘要，仅按规则与标题打分")
	}

	// Prefer backend/golang roles in title
	if strings.Contains(title, "golang") || strings.Contains(title, "go") || strings.Contains(title, "后端") {
		score += 20
		pros = append(pros, "岗位标题贴合后端/Go")
	}
	if strings.Contains(title, "实习") || strings.Contains(title, "兼职") || strings.Contains(title, "小时") {
		score -= 25
		risks = append(risks, "疑似实习/兼职")
	}
	if strings.Contains(title, "产品") || strings.Contains(title, "运营") || strings.Contains(title, "舆情") || strings.Contains(title, "医学") {
		score -= 30
		risks = append(risks, "岗位方向与研发匹配度低")
	}

	if score < 0 {
		score = 0
	}
	if score > 100 {
		score = 100
	}
	if len(pros) == 0 {
		pros = []string{"启发式评分（未配置 LLM）"}
	}
	if len(risks) == 0 {
		risks = []string{"未配置 LLM，评分仅供参考"}
	}
	return score, pros, risks, nil
}

func resumeTokens(summary string) []string {
	summary = strings.TrimSpace(summary)
	if summary == "" {
		return nil
	}
	// Try JSON summary from LLM summarizer
	var obj map[string]any
	if json.Unmarshal([]byte(summary), &obj) == nil {
		var out []string
		for _, key := range []string{"skills", "highlights"} {
			switch v := obj[key].(type) {
			case []any:
				for _, x := range v {
					if s, ok := x.(string); ok {
						out = append(out, tokenize(s)...)
					}
				}
			case string:
				out = append(out, tokenize(v)...)
			}
		}
		if s, ok := obj["salary_expect"].(string); ok {
			_ = s
		}
		if len(out) > 0 {
			return uniqueLower(out)
		}
	}
	return uniqueLower(tokenize(summary))
}

func tokenize(s string) []string {
	s = strings.ToLower(s)
	var b strings.Builder
	var out []string
	flush := func() {
		tok := strings.TrimSpace(b.String())
		b.Reset()
		if tok == "" {
			return
		}
		out = append(out, tok)
		// aliases
		if tok == "go" {
			out = append(out, "golang")
		}
		if tok == "golang" {
			out = append(out, "go")
		}
	}
	for _, r := range s {
		if unicode.IsLetter(r) || unicode.IsDigit(r) || r > 127 {
			b.WriteRune(r)
			continue
		}
		flush()
	}
	flush()
	return out
}

func uniqueLower(in []string) []string {
	seen := map[string]struct{}{}
	var out []string
	for _, s := range in {
		s = strings.ToLower(strings.TrimSpace(s))
		if s == "" || len(s) < 2 {
			continue
		}
		if _, ok := seen[s]; ok {
			continue
		}
		seen[s] = struct{}{}
		out = append(out, s)
	}
	return out
}

func countHits(hay string, keys []string) int {
	n := 0
	for _, k := range keys {
		if strings.Contains(hay, k) {
			n++
		}
	}
	return n
}

func min(a, b int) int {
	if a < b {
		return a
	}
	return b
}
