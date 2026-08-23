package httpapi

import (
	"bytes"
	"fmt"
	"net/http"

	"github.com/bandarr-io/poc-toolset/internal/report"
	"github.com/bandarr-io/poc-toolset/internal/store"
)

func publicReportMeta(m store.ReportMeta) map[string]any {
	return map[string]any{
		"id": m.ID, "generated_by": m.GeneratedByName, "verdict": m.Verdict,
		"sha256": m.SHA256, "bytes": m.Bytes, "created_at": m.CreatedAt,
	}
}

// archiveReport generates the PDF as of now and stores it: the formal record of
// what was handed over. The plain download endpoint stays for previews.
func (a *API) archiveReport(w http.ResponseWriter, r *http.Request) {
	u, _ := userFrom(r.Context())
	pocID := r.PathValue("id")

	// The archive is the record of handover: always the complete final variant.
	data, err := a.store.ReportDataFor(r.Context(), u, pocID, true)
	if err != nil {
		writeStoreErr(w, err, "could not assemble the report")
		return
	}
	var buf bytes.Buffer
	if err := report.Render(&buf, data, true); err != nil {
		writeErr(w, http.StatusInternalServerError, "could not render the report")
		return
	}
	m, err := a.store.SaveReport(r.Context(), u, pocID, data.Score.Verdict, buf.Bytes())
	if err != nil {
		writeStoreErr(w, err, "could not archive the report")
		return
	}
	a.audit(r.Context(), store.AuditEntry{
		ActorID: u.ID, ActorEmail: u.Email, POCID: pocID, Action: "report.archive",
		EntityType: "report", EntityID: m.ID,
		Detail: map[string]any{"sha256": m.SHA256, "verdict": m.Verdict}, IP: a.clientIP(r),
	})
	writeJSON(w, http.StatusCreated, publicReportMeta(m))
}

func (a *API) listReports(w http.ResponseWriter, r *http.Request) {
	u, _ := userFrom(r.Context())
	ms, err := a.store.ListReports(r.Context(), u, r.PathValue("id"))
	if err != nil {
		writeStoreErr(w, err, "could not list reports")
		return
	}
	out := make([]map[string]any, 0, len(ms))
	for _, m := range ms {
		out = append(out, publicReportMeta(m))
	}
	writeJSON(w, http.StatusOK, map[string]any{"reports": out})
}

func (a *API) archivedReportPDF(w http.ResponseWriter, r *http.Request) {
	u, _ := userFrom(r.Context())
	m, pdf, err := a.store.ReportPDF(r.Context(), u, r.PathValue("id"), r.PathValue("reportID"))
	if err != nil {
		writeStoreErr(w, err, "could not load the report")
		return
	}
	w.Header().Set("Content-Type", "application/pdf")
	w.Header().Set("Content-Length", fmt.Sprint(len(pdf)))
	w.Header().Set("Content-Disposition", fmt.Sprintf(
		`attachment; filename="poc-report-%s.pdf"`, m.CreatedAt.Format("2006-01-02-1504")))
	_, _ = w.Write(pdf)
}
