package resume_test

import (
	"archive/zip"
	"bytes"
	"strings"
	"testing"

	"aijianli/internal/resume"
)

func TestExtractTextDOCX(t *testing.T) {
	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	w, err := zw.Create("word/document.xml")
	if err != nil {
		t.Fatal(err)
	}
	_, err = w.Write([]byte(`<?xml version="1.0" encoding="UTF-8" standalone="yes"?>
<w:document xmlns:w="http://schemas.openxmlformats.org/wordprocessingml/2006/main">
  <w:body>
    <w:p><w:r><w:t>熟悉 Go 与分布式</w:t></w:r></w:p>
  </w:body>
</w:document>`))
	if err != nil {
		t.Fatal(err)
	}
	if err := zw.Close(); err != nil {
		t.Fatal(err)
	}

	text, err := resume.ExtractText("cv.docx", buf.Bytes())
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(text, "Go") {
		t.Fatalf("got %q", text)
	}
}

func TestExtractTextDOCXConcatRunsNoSpace(t *testing.T) {
	// Adjacent Chinese/ASCII runs must concatenate without inserted spaces.
	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	w, err := zw.Create("word/document.xml")
	if err != nil {
		t.Fatal(err)
	}
	_, err = w.Write([]byte(`<?xml version="1.0" encoding="UTF-8" standalone="yes"?>
<w:document xmlns:w="http://schemas.openxmlformats.org/wordprocessingml/2006/main">
  <w:body>
    <w:p>
      <w:r><w:t>熟悉</w:t></w:r>
      <w:r><w:t>Go</w:t></w:r>
      <w:r><w:t>与分布式</w:t></w:r>
    </w:p>
    <w:p>
      <w:r><w:t>五年</w:t></w:r>
      <w:r><w:tab/></w:r>
      <w:r><w:t>经验</w:t></w:r>
      <w:br/>
      <w:r><w:t>北京</w:t></w:r>
    </w:p>
  </w:body>
</w:document>`))
	if err != nil {
		t.Fatal(err)
	}
	if err := zw.Close(); err != nil {
		t.Fatal(err)
	}

	text, err := resume.ExtractText("cv.docx", buf.Bytes())
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(text, "熟悉 Go") || strings.Contains(text, "Go 与") {
		t.Fatalf("unexpected space-joined runs: %q", text)
	}
	if !strings.Contains(text, "熟悉Go与分布式") {
		t.Fatalf("want concatenated runs, got %q", text)
	}
	if !strings.Contains(text, "五年\t经验") {
		t.Fatalf("want tab between runs, got %q", text)
	}
	if !strings.Contains(text, "经验\n北京") {
		t.Fatalf("want break newline, got %q", text)
	}
}

func TestExtractTextDOCXMissingDocument(t *testing.T) {
	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	w, err := zw.Create("word/styles.xml")
	if err != nil {
		t.Fatal(err)
	}
	_, _ = w.Write([]byte(`<xml/>`))
	_ = zw.Close()

	_, err = resume.ExtractText("cv.docx", buf.Bytes())
	if err == nil || !strings.Contains(err.Error(), "document.xml") {
		t.Fatalf("want missing document error, got %v", err)
	}
}
