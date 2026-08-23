package httpapi

import (
	"net/http"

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
		})
	}
	writeJSON(w, http.StatusOK, map[string]any{"members": out})
}

func (a *API) addMember(w http.ResponseWriter, r *http.Request) {
	u, _ := userFrom(r.Context())
	var req struct {
		UserID string `json:"user_id"`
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
