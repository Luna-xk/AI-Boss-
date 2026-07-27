package resume

import (
	"archive/zip"
	"bytes"
	"context"
	"encoding/json"
	"encoding/xml"
	"fmt"
	"io"
	"path/filepath"
	"strings"
	"unicode/utf8"

	"github.com/ledongthuc/pdf"

	"aijianli/internal/llm"
)

// Summarizer turns raw resume text into a stored summary string.
type Summarizer interface {
	Summarize(ctx context.Context, raw string) (string, error)
}

// StaticSummarizer returns the raw text truncated to MaxLen (default 2000).
// Useful in tests and when pasting a summary without an LLM key.
type StaticSummarizer struct {
	MaxLen int
}

func (s StaticSummarizer) Summarize(ctx context.Context, raw string) (string, error) {
	_ = ctx
	max := s.MaxLen
	if max <= 0 {
		max = 2000
	}
	return truncateRunes(raw, max), nil
}

// truncateRunes keeps at most max runes so truncation never splits a UTF-8 code point.
func truncateRunes(s string, max int) string {
	if max <= 0 {
		return ""
	}
	n := 0
	for i := range s {
		if n == max {
			return s[:i]
		}
		n++
	}
	return s
}

// LLMSummarizer asks an OpenAI-compatible chat client for a structured resume summary.
type LLMSummarizer struct {
	Client *llm.Client
}

type resumeSummary struct {
	Skills       []string `json:"skills"`
	Years        any      `json:"years"`
	Cities       []string `json:"cities"`
	SalaryExpect string   `json:"salary_expect"`
	Highlights   []string `json:"highlights"`
}

const summarizeSystem = `You extract structured resume facts. Reply with ONLY a JSON object (no markdown) with keys:
skills (string array), years (number or string), cities (string array), salary_expect (string), highlights (string array).`

func (s LLMSummarizer) Summarize(ctx context.Context, raw string) (string, error) {
	if s.Client == nil {
		return "", fmt.Errorf("llm client is nil")
	}
	var out resumeSummary
	user := "Resume text:\n" + raw
	if err := s.Client.ChatJSON(ctx, summarizeSystem, user, &out); err != nil {
		return "", err
	}
	b, err := json.Marshal(out)
	if err != nil {
		return "", err
	}
	return string(b), nil
}

// ExtractText pulls plain text from a resume file by extension.
func ExtractText(filename string, content []byte) (string, error) {
	ext := strings.ToLower(filepath.Ext(filename))
	switch ext {
	case ".txt", ".md":
		return decodeUTF8(content), nil
	case ".pdf":
		return extractPDF(content)
	case ".docx":
		return extractDOCX(content)
	default:
		return "", fmt.Errorf("unsupported resume type: %s", ext)
	}
}

// Parse extracts text then summarizes via sum.
func Parse(ctx context.Context, filename string, content []byte, sum Summarizer) (rawText, summary string, err error) {
	rawText, err = ExtractText(filename, content)
	if err != nil {
		return "", "", err
	}
	if sum == nil {
		return "", "", fmt.Errorf("summarizer is nil")
	}
	summary, err = sum.Summarize(ctx, rawText)
	if err != nil {
		return rawText, "", err
	}
	return rawText, summary, nil
}

func decodeUTF8(content []byte) string {
	if utf8.Valid(content) {
		return string(content)
	}
	var b strings.Builder
	b.Grow(len(content))
	for len(content) > 0 {
		r, size := utf8.DecodeRune(content)
		b.WriteRune(r)
		content = content[size:]
	}
	return b.String()
}

func extractPDF(content []byte) (string, error) {
	r, err := pdf.NewReader(bytes.NewReader(content), int64(len(content)))
	if err != nil {
		return "", fmt.Errorf("pdf extract: %w", err)
	}
	var b strings.Builder
	total := r.NumPage()
	for i := 1; i <= total; i++ {
		p := r.Page(i)
		if p.V.IsNull() {
			continue
		}
		text, err := p.GetPlainText(nil)
		if err != nil {
			return "", fmt.Errorf("pdf extract page %d: %w", i, err)
		}
		b.WriteString(text)
		if i < total {
			b.WriteByte('\n')
		}
	}
	return b.String(), nil
}

func extractDOCX(content []byte) (string, error) {
	zr, err := zip.NewReader(bytes.NewReader(content), int64(len(content)))
	if err != nil {
		return "", fmt.Errorf("docx extract: %w", err)
	}
	var doc *zip.File
	for _, f := range zr.File {
		if f.Name == "word/document.xml" {
			doc = f
			break
		}
	}
	if doc == nil {
		return "", fmt.Errorf("docx extract: missing word/document.xml")
	}
	rc, err := doc.Open()
	if err != nil {
		return "", fmt.Errorf("docx extract: %w", err)
	}
	defer rc.Close()
	data, err := io.ReadAll(rc)
	if err != nil {
		return "", fmt.Errorf("docx extract: %w", err)
	}
	return xmlText(data), nil
}

// xmlText extracts WordprocessingML text: adjacent w:t runs are concatenated directly;
// newlines/tabs are inserted only at paragraph/break/tab boundaries.
func xmlText(data []byte) string {
	dec := xml.NewDecoder(bytes.NewReader(data))
	var b strings.Builder
	inT := false
	for {
		tok, err := dec.Token()
		if err != nil {
			break
		}
		switch t := tok.(type) {
		case xml.StartElement:
			switch t.Name.Local {
			case "t":
				inT = true
			case "br", "cr":
				b.WriteByte('\n')
			case "tab":
				b.WriteByte('\t')
			}
		case xml.EndElement:
			switch t.Name.Local {
			case "t":
				inT = false
			case "p":
				b.WriteByte('\n')
			}
		case xml.CharData:
			if inT {
				b.Write(t)
			}
		}
	}
	return strings.TrimSpace(b.String())
}
