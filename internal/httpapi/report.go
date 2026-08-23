package httpapi

import (
	"bytes"
	"fmt"
	"net/http"

	"github.com/bandarr-io/poc-toolset/internal/report"
	"github.com/bandarr-io/poc-toolset/internal/store"
)

// reportPDF renders the customer-facing report.
//
// Anyone on the engagement may download it, customers included: it contains
// strictly less than the interface already shows them, and store.ReportData has
// no field for Elastic-only notes at all.
func (a *API) reportPDF(w http.ResponseWriter, r *http.Request) {
	u, _ := userFrom(r.Context())
	pocID := r.PathValue("id")

	final := r.URL.Query().Get("final") == "1"
	data, err := a.store.ReportDataFor(r.Context(), u, pocID, final)
	if err != nil {
		writeStoreErr(w, err, "could not assemble the report")
		return
	}

	// Rendered to a buffer first so a failure mid-render produces a JSON error
	// rather than a truncated download.
	var buf bytes.Buffer
	if err := report.Render(&buf, data, true); err != nil {
		writeErr(w, http.StatusInternalServerError, "could not render the report")
		return
	}

	a.audit(r.Context(), store.AuditEntry{
		ActorID: u.ID, ActorEmail: u.Email, POCID: pocID, Action: "report.generate",
		EntityType: "poc", EntityID: pocID,
		Detail: map[string]any{"bytes": buf.Len(), "verdict": data.Score.Verdict},
		IP:     a.clientIP(r),
	})

	w.Header().Set("Content-Type", "application/pdf")
	w.Header().Set("Content-Length", fmt.Sprint(buf.Len()))
	w.Header().Set("Content-Disposition",
		fmt.Sprintf(`attachment; filename=%q`, report.Filename(data)))
	_, _ = w.Write(buf.Bytes())
}
