package httpapi

import (
	"archive/zip"
	"bytes"
	"context"
	"fmt"
	"io"
	"net/http"
	"path/filepath"
	"regexp"
	"strings"
	"time"

	"github.com/xuri/excelize/v2"

	"github.com/bandarr-io/poc-toolset/internal/store"
)

// Draft-from-file: the same review-and-accept drafting flow, fed by an
// uploaded document instead of pasted text. PDFs go to the model natively
// (it reads layout and scans better than any text dump); spreadsheets and
// word-processor files are flattened to text here first. This is authoring
// assistance, not an importer: nothing lands until the SA accepts rows.

const maxDraftUpload = 15 << 20 // 15MB

func (a *API) aiDraftFile(w http.ResponseWriter, r *http.Request) {
	u, _ := userFrom(r.Context())
	if a.ai == nil {
		writeErr(w, http.StatusServiceUnavailable, "the copilot is not configured")
		return
	}
	if _, err := a.store.GetPOC(r.Context(), u, r.PathValue("id")); err != nil {
		writeStoreErr(w, err, "not found")
		return
	}
	if err := r.ParseMultipartForm(maxDraftUpload); err != nil {
		writeErr(w, http.StatusBadRequest, "upload too large or malformed (15MB max)")
		return
	}
	file, header, err := r.FormFile("file")
	if err != nil {
		writeErr(w, http.StatusBadRequest, "attach the document as the \"file\" field")
		return
	}
	defer file.Close()
	data, err := io.ReadAll(io.LimitReader(file, maxDraftUpload+1))
	if err != nil || len(data) > maxDraftUpload {
		writeErr(w, http.StatusBadRequest, "could not read the upload (15MB max)")
		return
	}

	ctx, cancel := context.WithTimeout(r.Context(), 120*time.Second)
	defer cancel()

	ext := strings.ToLower(filepath.Ext(header.Filename))
	var raw string
	switch ext {
	case ".pdf":
		raw, err = a.ai.CompleteDoc(ctx, draftSystem,
			"Turn this document into the POC plan per your instructions.",
			data, "application/pdf", 16000)
		if err != nil {
			writeErr(w, http.StatusBadGateway, "the copilot did not answer: "+err.Error())
			return
		}
	default:
		text, xerr := extractText(ext, data)
		if xerr != nil {
			writeErr(w, http.StatusBadRequest, xerr.Error())
			return
		}
		if len(text) < 40 {
			writeErr(w, http.StatusBadRequest, "the document contained no usable text")
			return
		}
		if len(text) > 60000 {
			text = text[:60000]
		}
		raw, err = a.ai.Complete(ctx, draftSystem, text, 16000)
		if err != nil {
			writeErr(w, http.StatusBadGateway, "the copilot did not answer: "+err.Error())
			return
		}
	}

	prop, perr := parseDraft(raw)
	if perr != nil {
		writeErr(w, http.StatusBadGateway, "the copilot returned something unusable; try again")
		return
	}
	a.audit(r.Context(), store.AuditEntry{
		ActorID: u.ID, ActorEmail: u.Email, POCID: r.PathValue("id"), Action: "ai.draft",
		Detail: map[string]any{"file": header.Filename, "bytes": len(data), "sections": len(prop.Sections)},
		IP:     a.clientIP(r),
	})
	writeJSON(w, http.StatusOK, prop)
}

// extractText flattens a non-PDF document to plain text for the model.
func extractText(ext string, data []byte) (string, error) {
	switch ext {
	case ".txt", ".md", ".csv", ".tsv":
		return string(data), nil
	case ".xlsx", ".xlsm":
		return excelText(data)
	case ".docx":
		return docxText(data)
	case ".xls":
		return "", fmt.Errorf("legacy .xls is not supported -- save it as .xlsx and upload that")
	default:
		return "", fmt.Errorf("unsupported file type %q -- upload a PDF, .xlsx/.xlsm, .docx, .csv, or plain text", ext)
	}
}

// excelText dumps every sheet as tab-separated rows, sheet name as a header.
// Empty rows are skipped; the model sees the content, not the formatting.
func excelText(data []byte) (string, error) {
	f, err := excelize.OpenReader(bytes.NewReader(data))
	if err != nil {
		return "", fmt.Errorf("could not read the spreadsheet: %w", err)
	}
	defer f.Close()
	var b strings.Builder
	for _, sheet := range f.GetSheetList() {
		rows, err := f.GetRows(sheet)
		if err != nil {
			continue
		}
		fmt.Fprintf(&b, "=== Sheet: %s ===\n", sheet)
		for _, row := range rows {
			line := strings.TrimSpace(strings.Join(row, "\t"))
			if line != "" {
				b.WriteString(line + "\n")
			}
		}
		if b.Len() > 200000 {
			break
		}
	}
	return b.String(), nil
}

var xmlTag = regexp.MustCompile(`<[^>]*>`)

// docxText pulls the document XML out of the .docx zip and strips markup.
// Crude but sufficient: the model needs the words, not the styling.
func docxText(data []byte) (string, error) {
	zr, err := zip.NewReader(bytes.NewReader(data), int64(len(data)))
	if err != nil {
		return "", fmt.Errorf("could not read the .docx: %w", err)
	}
	for _, zf := range zr.File {
		if zf.Name != "word/document.xml" {
			continue
		}
		rc, err := zf.Open()
		if err != nil {
			return "", err
		}
		defer rc.Close()
		xml, err := io.ReadAll(io.LimitReader(rc, 20<<20))
		if err != nil {
			return "", err
		}
		s := string(xml)
		// Paragraph and break tags become newlines before markup is stripped,
		// so the prose keeps its line structure.
		s = strings.ReplaceAll(s, "</w:p>", "\n")
		s = strings.ReplaceAll(s, "<w:br/>", "\n")
		s = strings.ReplaceAll(s, "<w:tab/>", "\t")
		return strings.TrimSpace(xmlTag.ReplaceAllString(s, "")), nil
	}
	return "", fmt.Errorf("no document body found in the .docx")
}
