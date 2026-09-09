package httpapi

import (
	"fmt"
	"io"
	"net/http"
	"strings"

	"github.com/bandarr-io/poc-toolset/internal/blob"
	"github.com/bandarr-io/poc-toolset/internal/store"
)

// Upload limits. MinIO was chosen over Postgres bytea precisely so demo
// recordings fit, hence the generous cap.
const maxEvidenceBytes = 200 << 20 // 200 MB

// allowedEvidenceType keeps the store to things a browser can render or a
// reviewer can open: images, PDF, video. Executables and archives stay out.
func allowedEvidenceType(ct string) bool {
	if strings.HasPrefix(ct, "image/") || strings.HasPrefix(ct, "video/") {
		return true
	}
	switch ct {
	case "application/pdf", "text/plain", "text/csv":
		return true
	}
	return false
}

func publicEvidence(e store.Evidence) map[string]any {
	out := map[string]any{
		"id": e.ID, "filename": e.Filename, "content_type": e.ContentType,
		"bytes": e.Bytes, "sha256": e.SHA256,
		"uploaded_by": e.UploadedByName, "created_at": e.CreatedAt,
	}
	if e.RequirementID.Valid {
		out["requirement_id"] = e.RequirementID.String
	} else {
		out["requirement_id"] = nil
	}
	if e.MeetingID.Valid {
		out["meeting_id"] = e.MeetingID.String
	} else {
		out["meeting_id"] = nil
	}
	if e.QuestionID.Valid {
		out["question_id"] = e.QuestionID.String
	} else {
		out["question_id"] = nil
	}
	return out
}

// blobOr503 fails loudly when object storage is not configured, rather than
// half-working.
func (a *API) blobOr503(w http.ResponseWriter) (blob.Store, bool) {
	if a.blob == nil {
		writeErr(w, http.StatusServiceUnavailable,
			"evidence storage is not configured on this deployment")
		return nil, false
	}
	return a.blob, true
}

// uploadEvidence accepts one multipart file plus an optional requirement_id,
// meeting_id, or question_id field. Staff only; customers view, never upload.
func (a *API) uploadEvidence(w http.ResponseWriter, r *http.Request) {
	bs, ok := a.blobOr503(w)
	if !ok {
		return
	}
	u, _ := userFrom(r.Context())
	pocID := r.PathValue("id")

	r.Body = http.MaxBytesReader(w, r.Body, maxEvidenceBytes)
	if err := r.ParseMultipartForm(10 << 20); err != nil {
		writeErr(w, http.StatusRequestEntityTooLarge,
			fmt.Sprintf("upload too large or malformed (limit %d MB)", maxEvidenceBytes>>20))
		return
	}
	file, header, err := r.FormFile("file")
	if err != nil {
		writeErr(w, http.StatusBadRequest, "a file field named 'file' is required")
		return
	}
	defer file.Close()

	ct := header.Header.Get("Content-Type")
	if ct == "" {
		ct = "application/octet-stream"
	}
	if !allowedEvidenceType(ct) {
		writeErr(w, http.StatusUnsupportedMediaType,
			"only images, video, PDF, and plain text are accepted")
		return
	}

	e, err := a.store.CreateEvidence(r.Context(), u, bs, pocID, store.EvidenceInput{
		Filename:      header.Filename,
		ContentType:   ct,
		Size:          header.Size,
		RequirementID: r.FormValue("requirement_id"),
		MeetingID:     r.FormValue("meeting_id"),
		QuestionID:    r.FormValue("question_id"),
	}, file)
	if err != nil {
		writeStoreErr(w, err, "could not store the file")
		return
	}
	a.audit(r.Context(), store.AuditEntry{
		ActorID: u.ID, ActorEmail: u.Email, POCID: pocID, Action: "evidence.upload",
		EntityType: "evidence", EntityID: e.ID,
		Detail: map[string]any{"filename": e.Filename, "bytes": e.Bytes, "sha256": e.SHA256},
		IP:     a.clientIP(r),
	})
	writeJSON(w, http.StatusCreated, publicEvidence(e))
}

func (a *API) listEvidence(w http.ResponseWriter, r *http.Request) {
	u, _ := userFrom(r.Context())
	es, err := a.store.ListEvidence(r.Context(), u, r.PathValue("id"),
		r.URL.Query().Get("requirement_id"), r.URL.Query().Get("meeting_id"),
		r.URL.Query().Get("question_id"))
	if err != nil {
		writeStoreErr(w, err, "could not list evidence")
		return
	}
	out := make([]map[string]any, 0, len(es))
	for _, e := range es {
		out = append(out, publicEvidence(e))
	}
	writeJSON(w, http.StatusOK, map[string]any{"evidence": out})
}

// downloadEvidence streams the bytes. Inline disposition so images, PDFs, and
// video render in the browser tab rather than forcing a save.
func (a *API) downloadEvidence(w http.ResponseWriter, r *http.Request) {
	bs, ok := a.blobOr503(w)
	if !ok {
		return
	}
	u, _ := userFrom(r.Context())
	e, rc, err := a.store.OpenEvidence(r.Context(), u, bs, r.PathValue("id"), r.PathValue("evidenceID"))
	if err != nil {
		writeStoreErr(w, err, "could not open the file")
		return
	}
	defer rc.Close()

	w.Header().Set("Content-Type", e.ContentType)
	w.Header().Set("Content-Length", fmt.Sprint(e.Bytes))
	w.Header().Set("Content-Disposition", fmt.Sprintf(`inline; filename=%q`, e.Filename))
	w.Header().Set("X-Content-Type-Options", "nosniff")
	_, _ = io.Copy(w, rc)
}

func (a *API) deleteEvidence(w http.ResponseWriter, r *http.Request) {
	bs, ok := a.blobOr503(w)
	if !ok {
		return
	}
	u, _ := userFrom(r.Context())
	pocID := r.PathValue("id")
	id := r.PathValue("evidenceID")
	if err := a.store.DeleteEvidence(r.Context(), u, bs, pocID, id); err != nil {
		writeStoreErr(w, err, "could not delete the file")
		return
	}
	a.audit(r.Context(), store.AuditEntry{
		ActorID: u.ID, ActorEmail: u.Email, POCID: pocID, Action: "evidence.delete",
		EntityType: "evidence", EntityID: id, IP: a.clientIP(r),
	})
	w.WriteHeader(http.StatusNoContent)
}
