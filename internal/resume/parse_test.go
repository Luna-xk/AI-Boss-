package resume_test

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"unicode/utf8"

	"aijianli/internal/llm"
	"aijianli/internal/resume"
)

func TestExtractTextPlain(t *testing.T) {
	text, err := resume.ExtractText("me.txt", []byte("熟悉 Go 与分布式"))
	if err != nil || !strings.Contains(text, "Go") {
		t.Fatalf("got %q err=%v", text, err)
	}
}

func TestExtractTextMarkdown(t *testing.T) {
	text, err := resume.ExtractText("me.md", []byte("# 技能\n熟悉 Go"))
	if err != nil || !strings.Contains(text, "Go") {
		t.Fatalf("got %q err=%v", text, err)
	}
}

func TestExtractTextUnsupported(t *testing.T) {
	_, err := resume.ExtractText("me.docx.bak", []byte("x"))
	if err == nil || !strings.Contains(err.Error(), "unsupported resume type") {
		t.Fatalf("want unsupported resume type, got %v", err)
	}
}

func TestExtractTextPDFInvalid(t *testing.T) {
	_, err := resume.ExtractText("me.pdf", []byte("not a pdf"))
	if err == nil || !strings.Contains(err.Error(), "pdf extract") {
		t.Fatalf("want pdf extract error, got %v", err)
	}
}

func TestExtractTextInvalidUTF8Replaced(t *testing.T) {
	// 0xff is invalid UTF-8; should not error, replacement rune allowed
	text, err := resume.ExtractText("me.txt", []byte("Go\xff工程师"))
	if err != nil {
		t.Fatalf("err=%v", err)
	}
	if !strings.Contains(text, "Go") {
		t.Fatalf("got %q", text)
	}
}

func TestStaticSummarizerTruncates(t *testing.T) {
	raw := strings.Repeat("a", 300)
	sum := resume.StaticSummarizer{MaxLen: 50}
	out, err := sum.Summarize(context.Background(), raw)
	if err != nil {
		t.Fatal(err)
	}
	if utf8.RuneCountInString(out) != 50 {
		t.Fatalf("got runeCount=%d want 50", utf8.RuneCountInString(out))
	}
}

func TestStaticSummarizerTruncatesUTF8(t *testing.T) {
	// Chinese runes are multi-byte; truncation must not split a code point.
	raw := "工程师ABC"
	sum := resume.StaticSummarizer{MaxLen: 3}
	out, err := sum.Summarize(context.Background(), raw)
	if err != nil {
		t.Fatal(err)
	}
	if out != "工程师" {
		t.Fatalf("got %q want %q", out, "工程师")
	}
	if !utf8.ValidString(out) {
		t.Fatalf("invalid UTF-8: %q", out)
	}
}

func TestParseWithStaticSummarizer(t *testing.T) {
	raw, summary, err := resume.Parse(context.Background(), "me.txt", []byte("熟悉 Go 与分布式"), resume.StaticSummarizer{MaxLen: 100})
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(raw, "Go") {
		t.Fatalf("raw=%q", raw)
	}
	if summary == "" {
		t.Fatal("empty summary")
	}
}

type fakeSummarizer struct {
	summary string
	err     error
}

func (f fakeSummarizer) Summarize(ctx context.Context, raw string) (string, error) {
	return f.summary, f.err
}

func TestParsePropagatesSummarizerError(t *testing.T) {
	_, _, err := resume.Parse(context.Background(), "me.txt", []byte("Go"), fakeSummarizer{err: context.Canceled})
	if err == nil {
		t.Fatal("want error")
	}
}

func TestLLMSummarizerMarshalsJSON(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_ = json.NewEncoder(w).Encode(map[string]any{
			"choices": []map[string]any{
				{"message": map[string]any{
					"content": `{"skills":["Go"],"years":5,"cities":["北京"],"salary_expect":"25-40K","highlights":["分布式"]}`,
				}},
			},
		})
	}))
	t.Cleanup(srv.Close)

	client := &llm.Client{
		BaseURL:    srv.URL + "/v1",
		APIKey:     "test",
		Model:      "m",
		HTTPClient: srv.Client(),
	}
	_, summary, err := resume.Parse(context.Background(), "me.txt", []byte("熟悉 Go"), resume.LLMSummarizer{Client: client})
	if err != nil {
		t.Fatal(err)
	}
	var got map[string]any
	if err := json.Unmarshal([]byte(summary), &got); err != nil {
		t.Fatalf("summary not JSON: %v", err)
	}
	for _, k := range []string{"skills", "years", "cities", "salary_expect", "highlights"} {
		if _, ok := got[k]; !ok {
			t.Fatalf("missing key %s in %v", k, got)
		}
	}
}
