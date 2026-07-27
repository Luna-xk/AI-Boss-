package api

import (
	"io"
	"net/http"
	"path/filepath"
	"strings"
	"time"

	"aijianli/internal/model"
	"aijianli/internal/resume"
	"aijianli/internal/store"
)

func (a *API) handleProfileGet(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		writeErr(w, http.StatusMethodNotAllowed, "method_not_allowed", "method not allowed")
		return
	}
	p, err := a.store.GetProfile()
	if err != nil {
		if err == store.ErrNotFound {
			writeErr(w, http.StatusNotFound, "not_found", "profile not found")
			return
		}
		writeErr(w, http.StatusInternalServerError, "internal", err.Error())
		return
	}
	// Omit large raw_text from default GET response.
	out := map[string]any{
		"id":         p.ID,
		"raw_path":   p.RawPath,
		"summary":    p.Summary,
		"updated_at": p.UpdatedAt,
	}
	writeJSON(w, http.StatusOK, out)
}

func (a *API) handleProfileUpload(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeErr(w, http.StatusMethodNotAllowed, "method_not_allowed", "method not allowed")
		return
	}
	if err := r.ParseMultipartForm(16 << 20); err != nil {
		writeErr(w, http.StatusBadRequest, "bad_request", "invalid multipart form")
		return
	}
	file, hdr, err := r.FormFile("file")
	if err != nil {
		writeErr(w, http.StatusBadRequest, "bad_request", "missing file")
		return
	}
	defer file.Close()
	content, err := io.ReadAll(file)
	if err != nil {
		writeErr(w, http.StatusBadRequest, "bad_request", "read file failed")
		return
	}
	filename := hdr.Filename
	if filename == "" {
		filename = "resume.txt"
	}

	summaryField := strings.TrimSpace(r.FormValue("summary"))
	var rawText, summary string
	if summaryField != "" {
		rawText, err = resume.ExtractText(filename, content)
		if err != nil {
			writeErr(w, http.StatusBadRequest, "bad_request", err.Error())
			return
		}
		summary = summaryField
	} else {
		sum := a.summarizer
		if sum == nil {
			sum = resume.StaticSummarizer{}
		}
		rawText, summary, err = resume.Parse(r.Context(), filename, content, sum)
		if err != nil {
			writeErr(w, http.StatusBadRequest, "bad_request", err.Error())
			return
		}
	}

	p, err := a.store.UpsertProfile(model.Profile{
		RawPath:   filepath.Base(filename),
		RawText:   rawText,
		Summary:   summary,
		UpdatedAt: time.Now().UTC(),
	})
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "internal", err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"id":         p.ID,
		"raw_path":   p.RawPath,
		"summary":    p.Summary,
		"updated_at": p.UpdatedAt,
	})
}
