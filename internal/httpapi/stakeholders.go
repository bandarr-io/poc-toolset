package httpapi

import (
	"net/http"

	"github.com/bandarr-io/poc-toolset/internal/store"
)

func publicStakeholder(p store.Stakeholder) map[string]any {
	out := map[string]any{
		"id": p.ID, "name": p.Name, "email": p.Email, "role": p.Role,
		"org_side": p.OrgSide,
		// Sessions this person actually turned up to. A query, never a column.
		"attended":   p.Attended,
		"updated_at": p.UpdatedAt,
	}
	if p.TeamID.Valid {
		out["team_id"] = p.TeamID.String
	} else {
		out["team_id"] = nil
	}
	return out
}

// stakeholderReq is a patch: an absent field is left alone, so correcting a
// role does not require the client to resend the name and side.
type stakeholderReq struct {
	Name    *string `json:"name"`
	Email   *string `json:"email"`
	Role    *string `json:"role"`
	OrgSide *string `json:"org_side"`
	TeamID  *string `json:"team_id"`
}

func (r stakeholderReq) input() store.StakeholderInput {
	return store.StakeholderInput{
		Name: r.Name, Email: r.Email, Role: r.Role, OrgSide: r.OrgSide, TeamID: r.TeamID,
	}
}

func (a *API) listStakeholders(w http.ResponseWriter, r *http.Request) {
	u, _ := userFrom(r.Context())
	list, err := a.store.ListStakeholders(r.Context(), u, r.PathValue("id"))
	if err != nil {
		writeStoreErr(w, err, "could not list stakeholders")
		return
	}
	out := make([]map[string]any, 0, len(list))
	for _, p := range list {
		out = append(out, publicStakeholder(p))
	}
	writeJSON(w, http.StatusOK, map[string]any{"stakeholders": out})
}

func (a *API) createStakeholder(w http.ResponseWriter, r *http.Request) {
	u, _ := userFrom(r.Context())
	var req stakeholderReq
	if err := decode(r, &req); err != nil {
		writeErr(w, http.StatusBadRequest, errBadInput.Error())
		return
	}
	pocID := r.PathValue("id")
	p, err := a.store.CreateStakeholder(r.Context(), u, pocID, req.input())
	if err != nil {
		writeStoreErr(w, err, "could not add the stakeholder")
		return
	}
	a.audit(r.Context(), store.AuditEntry{
		ActorID: u.ID, ActorEmail: u.Email, POCID: pocID, Action: "stakeholder.create",
		EntityType: "stakeholder", EntityID: p.ID,
		Detail: map[string]any{"name": p.Name, "org_side": p.OrgSide}, IP: a.clientIP(r),
	})
	writeJSON(w, http.StatusCreated, publicStakeholder(p))
}

func (a *API) patchStakeholder(w http.ResponseWriter, r *http.Request) {
	u, _ := userFrom(r.Context())
	var req stakeholderReq
	if err := decode(r, &req); err != nil {
		writeErr(w, http.StatusBadRequest, errBadInput.Error())
		return
	}
	pocID, id := r.PathValue("id"), r.PathValue("stakeholderID")
	p, err := a.store.UpdateStakeholder(r.Context(), u, pocID, id, req.input())
	if err != nil {
		writeStoreErr(w, err, "could not update the stakeholder")
		return
	}
	a.audit(r.Context(), store.AuditEntry{
		ActorID: u.ID, ActorEmail: u.Email, POCID: pocID, Action: "stakeholder.update",
		EntityType: "stakeholder", EntityID: p.ID,
		Detail: map[string]any{"name": p.Name}, IP: a.clientIP(r),
	})
	writeJSON(w, http.StatusOK, publicStakeholder(p))
}

func (a *API) deleteStakeholder(w http.ResponseWriter, r *http.Request) {
	a.deleteThing(w, r, "stakeholder", r.PathValue("stakeholderID"), a.store.DeleteStakeholder)
}
