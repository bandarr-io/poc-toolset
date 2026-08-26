package httpapi

import (
	"io"
	"net/http"
	"strings"

	"github.com/bandarr-io/poc-toolset/internal/store"
)

func (a *API) listMembers(w http.ResponseWriter, r *http.Request) {
	u, _ := userFrom(r.Context())
	ms, err := a.store.ListMembers(r.Context(), u, r.PathValue("id"))
	if err != nil {
		writeStoreErr(w, err, "could not list members")
		return
	}
	out := make([]map[string]any, 0, len(ms))
	for _, m := range ms {
		out = append(out, map[string]any{
			"user_id": m.UserID, "email": m.Email, "display_name": m.DisplayName,
			"role": m.Role, "added_at": m.AddedAt,
			"engagement_role": m.EngagementRole,
		})
	}
	writeJSON(w, http.StatusOK, map[string]any{"members": out})
}

func (a *API) addMember(w http.ResponseWriter, r *http.Request) {
	u, _ := userFrom(r.Context())
	var req struct {
		UserID string `json:"user_id"`
		Role   string `json:"engagement_role"`
	}
	if err := decode(r, &req); err != nil {
		writeErr(w, http.StatusBadRequest, errBadInput.Error())
		return
	}
	pocID := r.PathValue("id")
	if err := a.store.AddMember(r.Context(), u, pocID, req.UserID); err != nil {
		writeStoreErr(w, err, "could not add member")
		return
	}
	a.audit(r.Context(), store.AuditEntry{
		ActorID: u.ID, ActorEmail: u.Email, POCID: pocID, Action: "member.add",
		EntityType: "membership", EntityID: req.UserID, IP: a.clientIP(r),
	})
	w.WriteHeader(http.StatusNoContent)
}

func (a *API) removeMember(w http.ResponseWriter, r *http.Request) {
	u, _ := userFrom(r.Context())
	pocID := r.PathValue("id")
	target := r.PathValue("userID")
	if err := a.store.RemoveMember(r.Context(), u, pocID, target); err != nil {
		writeStoreErr(w, err, "could not remove member")
		return
	}
	a.audit(r.Context(), store.AuditEntry{
		ActorID: u.ID, ActorEmail: u.Email, POCID: pocID, Action: "member.remove",
		EntityType: "membership", EntityID: target, IP: a.clientIP(r),
	})
	w.WriteHeader(http.StatusNoContent)
}

func (a *API) staffDirectory(w http.ResponseWriter, r *http.Request) {
	u, _ := userFrom(r.Context())
	staff, err := a.store.StaffDirectory(r.Context(), u)
	if err != nil {
		writeStoreErr(w, err, "could not list staff")
		return
	}
	out := make([]map[string]any, 0, len(staff))
	for _, s := range staff {
		out = append(out, publicUser(s))
	}
	writeJSON(w, http.StatusOK, map[string]any{"staff": out})
}

// deletePOC is the governance act: admin only, everything goes, audit survives.
func (a *API) deletePOC(w http.ResponseWriter, r *http.Request) {
	u, _ := userFrom(r.Context())
	pocID := r.PathValue("id")
	p, err := a.store.GetPOC(r.Context(), u, pocID)
	if err != nil {
		writeStoreErr(w, err, "could not load the engagement")
		return
	}
	if err := a.store.DeletePOC(r.Context(), u, a.blob, pocID); err != nil {
		writeStoreErr(w, err, "could not delete the engagement")
		return
	}
	// The FK nulls poc_id on old audit rows; this entry records the act itself.
	a.audit(r.Context(), store.AuditEntry{
		ActorID: u.ID, ActorEmail: u.Email, Action: "poc.delete",
		EntityType: "poc", EntityID: pocID,
		Detail: map[string]any{"customer_name": p.CustomerName, "slug": p.Slug},
		IP:     a.clientIP(r),
	})
	w.WriteHeader(http.StatusNoContent)
}

// ---------------------------------------------------------------- logo

// uploadPOCLogo sets the customer logo used on reports. Staff only.
func (a *API) uploadPOCLogo(w http.ResponseWriter, r *http.Request) {
	u, _ := userFrom(r.Context())
	pocID := r.PathValue("id")

	r.Body = http.MaxBytesReader(w, r.Body, 2<<20)
	if err := r.ParseMultipartForm(2 << 20); err != nil {
		writeErr(w, http.StatusRequestEntityTooLarge, "logo too large (limit 2 MB)")
		return
	}
	file, header, err := r.FormFile("file")
	if err != nil {
		writeErr(w, http.StatusBadRequest, "a file field named 'file' is required")
		return
	}
	defer file.Close()
	data, err := io.ReadAll(file)
	if err != nil {
		writeErr(w, http.StatusBadRequest, "could not read the file")
		return
	}
	if err := a.store.SetPOCLogo(r.Context(), u, pocID, header.Header.Get("Content-Type"), data); err != nil {
		writeStoreErr(w, err, "could not store the logo")
		return
	}
	a.audit(r.Context(), store.AuditEntry{
		ActorID: u.ID, ActorEmail: u.Email, POCID: pocID, Action: "poc.logo",
		EntityType: "poc", EntityID: pocID,
		Detail: map[string]any{"filename": header.Filename, "bytes": len(data)}, IP: a.clientIP(r),
	})
	w.WriteHeader(http.StatusNoContent)
}

func (a *API) getPOCLogo(w http.ResponseWriter, r *http.Request) {
	u, _ := userFrom(r.Context())
	ct, data, err := a.store.POCLogo(r.Context(), u, r.PathValue("id"))
	if err != nil {
		writeStoreErr(w, err, "no logo")
		return
	}
	w.Header().Set("Content-Type", ct)
	w.Header().Set("Cache-Control", "no-cache")
	_, _ = w.Write(data)
}

func (a *API) deletePOCLogo(w http.ResponseWriter, r *http.Request) {
	u, _ := userFrom(r.Context())
	pocID := r.PathValue("id")
	if err := a.store.ClearPOCLogo(r.Context(), u, pocID); err != nil {
		writeStoreErr(w, err, "could not remove the logo")
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// ------------------------------------------------------- salesforce link

func (a *API) getOpportunity(w http.ResponseWriter, r *http.Request) {
	u, _ := userFrom(r.Context())
	o, err := a.store.POCOpportunity(r.Context(), u, r.PathValue("id"))
	if err != nil {
		writeStoreErr(w, err, "could not load opportunity link")
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"id": o.ID, "name": o.Name})
}

func (a *API) setOpportunity(w http.ResponseWriter, r *http.Request) {
	u, _ := userFrom(r.Context())
	var req struct {
		ID   string `json:"id"`
		Name string `json:"name"`
	}
	if err := decode(r, &req); err != nil {
		writeErr(w, http.StatusBadRequest, errBadInput.Error())
		return
	}
	pocID := r.PathValue("id")
	if err := a.store.SetPOCOpportunity(r.Context(), u, pocID, store.Opportunity{ID: req.ID, Name: req.Name}); err != nil {
		writeStoreErr(w, err, "could not set opportunity link")
		return
	}
	action := "poc.opportunity.set"
	if strings.TrimSpace(req.ID) == "" {
		action = "poc.opportunity.clear"
	}
	a.audit(r.Context(), store.AuditEntry{
		ActorID: u.ID, ActorEmail: u.Email, POCID: pocID, Action: action,
		EntityType: "poc", EntityID: pocID,
		Detail: map[string]any{"opportunity_id": req.ID}, IP: a.clientIP(r),
	})
	writeJSON(w, http.StatusOK, map[string]string{"id": req.ID, "name": req.Name})
}

// setMemberRole changes what one person may do on this engagement.
func (a *API) setMemberRole(w http.ResponseWriter, r *http.Request) {
	u, _ := userFrom(r.Context())
	var req struct {
		Role string `json:"engagement_role"`
	}
	if err := decode(r, &req); err != nil {
		writeErr(w, http.StatusBadRequest, errBadInput.Error())
		return
	}
	pocID, userID := r.PathValue("id"), r.PathValue("userID")
	if err := a.store.SetMemberRole(r.Context(), u, pocID, userID, store.MembershipRole(req.Role)); err != nil {
		writeStoreErr(w, err, "could not change the role")
		return
	}
	a.audit(r.Context(), store.AuditEntry{
		ActorID: u.ID, ActorEmail: u.Email, POCID: pocID, Action: "member.role",
		EntityType: "user", EntityID: userID,
		Detail: map[string]any{"engagement_role": req.Role}, IP: a.clientIP(r),
	})
	writeJSON(w, http.StatusOK, map[string]string{"engagement_role": req.Role})
}
