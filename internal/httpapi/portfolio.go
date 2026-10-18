package httpapi

import (
	"net/http"

	"github.com/bandarr-io/poc-toolset/internal/store"
)

// portfolio backs the engagement list: every visible POC with its aggregates.
func (a *API) portfolio(w http.ResponseWriter, r *http.Request) {
	u, _ := userFrom(r.Context())
	rows, err := a.store.Portfolio(r.Context(), u)
	if err != nil {
		writeStoreErr(w, err, "could not load the portfolio")
		return
	}
	out := make([]map[string]any, 0, len(rows))
	for _, p := range rows {
		m := publicPOC(p.POC)
		m["total"] = p.Total
		m["confirmed"] = p.Confirmed
		m["rejected"] = p.Rejected
		m["verdict"] = p.Verdict
		m["blocked"] = p.Blocked
		m["overdue"] = p.Overdue
		m["open_questions"] = p.OpenQuestions
		if p.NextDemo.Valid {
			m["next_demo"] = p.NextDemo.Time
		} else {
			m["next_demo"] = nil
		}
		if p.ClosedOn.Valid {
			m["closed_on"] = p.ClosedOn.Time.Format("2006-01-02")
		} else {
			m["closed_on"] = nil
		}
		out = append(out, m)
	}
	writeJSON(w, http.StatusOK, map[string]any{"pocs": out})
}

func (a *API) patchPOC(w http.ResponseWriter, r *http.Request) {
	u, _ := userFrom(r.Context())
	// A real patch: status and name are each applied only when sent.
	var req struct {
		Status       *string `json:"status"`
		CustomerName *string `json:"customer_name"`
	}
	if err := decode(r, &req); err != nil || (req.Status == nil && req.CustomerName == nil) {
		writeErr(w, http.StatusBadRequest, errBadInput.Error())
		return
	}
	before, err := a.store.GetPOC(r.Context(), u, r.PathValue("id"))
	if err != nil {
		writeStoreErr(w, err, "could not update the engagement")
		return
	}
	p := before
	if req.CustomerName != nil {
		if p, err = a.store.RenamePOC(r.Context(), u, before.ID, *req.CustomerName); err != nil {
			writeStoreErr(w, err, "could not rename the engagement")
			return
		}
		if p.CustomerName != before.CustomerName {
			a.audit(r.Context(), store.AuditEntry{
				ActorID: u.ID, ActorEmail: u.Email, POCID: p.ID, Action: "poc.rename",
				EntityType: "poc", EntityID: p.ID,
				Detail: map[string]any{"from": before.CustomerName, "to": p.CustomerName}, IP: a.clientIP(r),
			})
		}
	}
	if req.Status == nil {
		writeJSON(w, http.StatusOK, publicPOC(p))
		return
	}
	p, err = a.store.SetPOCStatus(r.Context(), u, before.ID, *req.Status)
	if err != nil {
		writeStoreErr(w, err, "could not update the engagement")
		return
	}
	a.audit(r.Context(), store.AuditEntry{
		ActorID: u.ID, ActorEmail: u.Email, POCID: p.ID, Action: "poc.status",
		EntityType: "poc", EntityID: p.ID,
		Detail: map[string]any{"status": p.Status}, IP: a.clientIP(r),
	})
	// Leaving active is the close, whether it lands on closed or archived.
	// closed -> archived is not a second close and writes nothing.
	if before.Status == "active" && p.Status != "active" {
		a.twentyWriteback(r.Context(), u, p, a.clientIP(r))
	}
	writeJSON(w, http.StatusOK, publicPOC(p))
}

// search spans every engagement the caller can see.
func (a *API) search(w http.ResponseWriter, r *http.Request) {
	u, _ := userFrom(r.Context())
	hits, err := a.store.Search(r.Context(), u, r.URL.Query().Get("q"))
	if err != nil {
		writeStoreErr(w, err, "search failed")
		return
	}
	out := make([]map[string]any, 0, len(hits))
	for _, h := range hits {
		out = append(out, map[string]any{
			"kind": h.Kind, "poc_id": h.POCID, "poc_name": h.POCName,
			"title": h.Title, "sub": h.Sub,
		})
	}
	writeJSON(w, http.StatusOK, map[string]any{"hits": out})
}

// setTarget sets or clears the engagement's target close date.
func (a *API) setTarget(w http.ResponseWriter, r *http.Request) {
	u, _ := userFrom(r.Context())
	var req struct {
		TargetCloseOn string `json:"target_close_on"`
	}
	if err := decode(r, &req); err != nil {
		writeErr(w, http.StatusBadRequest, errBadInput.Error())
		return
	}
	p, err := a.store.SetPOCTarget(r.Context(), u, r.PathValue("id"), req.TargetCloseOn)
	if err != nil {
		writeStoreErr(w, err, "could not set the target date")
		return
	}
	a.audit(r.Context(), store.AuditEntry{
		ActorID: u.ID, ActorEmail: u.Email, POCID: p.ID, Action: "poc.target",
		EntityType: "poc", EntityID: p.ID,
		Detail: map[string]any{"target_close_on": req.TargetCloseOn}, IP: a.clientIP(r),
	})
	writeJSON(w, http.StatusOK, publicPOC(p))
}
