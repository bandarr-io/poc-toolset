package httpapi

import (
	"net/http"

	"github.com/bandarr-io/poc-toolset/internal/store"
)

func publicDemo(d store.DemoEvent) map[string]any {
	out := map[string]any{
		"id": d.ID, "title": d.Title, "duration_mins": d.DurationMins,
		"status": d.Status, "location": d.Location, "notes": d.Notes,
		"requirement_ids": orEmpty(d.RequirementIDs),
	}
	if d.ScheduledFor.Valid {
		out["scheduled_for"] = d.ScheduledFor.Time
	} else {
		out["scheduled_for"] = nil
	}
	if d.DeliveredOn.Valid {
		out["delivered_on"] = d.DeliveredOn.Time.Format("2006-01-02")
	} else {
		out["delivered_on"] = nil
	}
	return out
}

func publicAction(a store.ActionItem) map[string]any {
	out := map[string]any{
		"id": a.ID, "title": a.Title, "detail": a.Detail,
		"owner_side": a.OwnerSide, "owner_name": a.OwnerName, "status": a.Status,
		"created_at": a.CreatedAt,
	}
	if a.DueOn.Valid {
		out["due_on"] = a.DueOn.Time.Format("2006-01-02")
	} else {
		out["due_on"] = nil
	}
	if a.RequirementID.Valid {
		out["requirement_id"] = a.RequirementID.String
	} else {
		out["requirement_id"] = nil
	}
	return out
}

// ---------------------------------------------------------------- demos

func (a *API) listDemos(w http.ResponseWriter, r *http.Request) {
	u, _ := userFrom(r.Context())
	ds, err := a.store.ListDemos(r.Context(), u, r.PathValue("id"))
	if err != nil {
		writeStoreErr(w, err, "could not list demos")
		return
	}
	out := make([]map[string]any, 0, len(ds))
	for _, d := range ds {
		out = append(out, publicDemo(d))
	}
	writeJSON(w, http.StatusOK, map[string]any{"demos": out})
}

func (a *API) createDemo(w http.ResponseWriter, r *http.Request) {
	u, _ := userFrom(r.Context())
	var req struct {
		Title string `json:"title"`
	}
	if err := decode(r, &req); err != nil {
		writeErr(w, http.StatusBadRequest, errBadInput.Error())
		return
	}
	pocID := r.PathValue("id")
	d, err := a.store.CreateDemo(r.Context(), u, pocID, req.Title)
	if err != nil {
		writeStoreErr(w, err, "could not create demo")
		return
	}
	a.audit(r.Context(), store.AuditEntry{
		ActorID: u.ID, ActorEmail: u.Email, POCID: pocID, Action: "demo.create",
		EntityType: "demo", EntityID: d.ID,
		Detail: map[string]any{"title": d.Title}, IP: a.clientIP(r),
	})
	writeJSON(w, http.StatusCreated, publicDemo(d))
}

type patchDemoReq struct {
	Title          *string   `json:"title"`
	ScheduledFor   *string   `json:"scheduled_for"`
	DurationMins   *int      `json:"duration_mins"`
	Status         *string   `json:"status"`
	Location       *string   `json:"location"`
	Notes          *string   `json:"notes"`
	RequirementIDs *[]string `json:"requirement_ids"`
}

func (a *API) patchDemo(w http.ResponseWriter, r *http.Request) {
	u, _ := userFrom(r.Context())
	var req patchDemoReq
	if err := decode(r, &req); err != nil {
		writeErr(w, http.StatusBadRequest, errBadInput.Error())
		return
	}
	pocID := r.PathValue("id")
	d, err := a.store.UpdateDemo(r.Context(), u, pocID, r.PathValue("demoID"), store.DemoInput{
		Title: req.Title, ScheduledFor: req.ScheduledFor, DurationMins: req.DurationMins,
		Status: req.Status, Location: req.Location, Notes: req.Notes,
		RequirementIDs: req.RequirementIDs,
	})
	if err != nil {
		writeStoreErr(w, err, "could not update demo")
		return
	}
	action := "demo.update"
	if req.Status != nil && *req.Status == "delivered" {
		// Worth its own audit line: this is what moves the scorecard.
		action = "demo.delivered"
	}
	a.audit(r.Context(), store.AuditEntry{
		ActorID: u.ID, ActorEmail: u.Email, POCID: pocID, Action: action,
		EntityType: "demo", EntityID: d.ID,
		Detail: map[string]any{"requirements": len(d.RequirementIDs)}, IP: a.clientIP(r),
	})
	if action == "demo.delivered" {
		// One line per covered requirement, so each requirement's own history
		// shows how its demonstrated_on came to be -- delivery is the main
		// path that stamps it, and it must not be invisible there.
		for _, reqID := range d.RequirementIDs {
			a.audit(r.Context(), store.AuditEntry{
				ActorID: u.ID, ActorEmail: u.Email, POCID: pocID,
				Action: "requirement.demonstrated", EntityType: "requirement", EntityID: reqID,
				Detail: map[string]any{"via_demo": d.Title}, IP: a.clientIP(r),
			})
		}
	}
	writeJSON(w, http.StatusOK, publicDemo(d))
}

func (a *API) deleteDemo(w http.ResponseWriter, r *http.Request) {
	a.deleteThing(w, r, "demo", r.PathValue("demoID"), a.store.DeleteDemo)
}

// ---------------------------------------------------------------- action items

func (a *API) listActions(w http.ResponseWriter, r *http.Request) {
	u, _ := userFrom(r.Context())
	items, err := a.store.ListActionItems(r.Context(), u, r.PathValue("id"))
	if err != nil {
		writeStoreErr(w, err, "could not list action items")
		return
	}
	out := make([]map[string]any, 0, len(items))
	for _, it := range items {
		out = append(out, publicAction(it))
	}
	writeJSON(w, http.StatusOK, map[string]any{"action_items": out})
}

func (a *API) createAction(w http.ResponseWriter, r *http.Request) {
	u, _ := userFrom(r.Context())
	var req struct {
		Title string `json:"title"`
	}
	if err := decode(r, &req); err != nil {
		writeErr(w, http.StatusBadRequest, errBadInput.Error())
		return
	}
	pocID := r.PathValue("id")
	it, err := a.store.CreateActionItem(r.Context(), u, pocID, req.Title)
	if err != nil {
		writeStoreErr(w, err, "could not create action item")
		return
	}
	a.audit(r.Context(), store.AuditEntry{
		ActorID: u.ID, ActorEmail: u.Email, POCID: pocID, Action: "action.create",
		EntityType: "action_item", EntityID: it.ID, IP: a.clientIP(r),
	})
	writeJSON(w, http.StatusCreated, publicAction(it))
}

type patchActionReq struct {
	Title         *string `json:"title"`
	Detail        *string `json:"detail"`
	OwnerSide     *string `json:"owner_side"`
	OwnerName     *string `json:"owner_name"`
	Status        *string `json:"status"`
	DueOn         *string `json:"due_on"`
	RequirementID *string `json:"requirement_id"`
}

func (a *API) patchAction(w http.ResponseWriter, r *http.Request) {
	u, _ := userFrom(r.Context())
	var req patchActionReq
	if err := decode(r, &req); err != nil {
		writeErr(w, http.StatusBadRequest, errBadInput.Error())
		return
	}
	pocID := r.PathValue("id")
	it, err := a.store.UpdateActionItem(r.Context(), u, pocID, r.PathValue("itemID"), store.ActionInput{
		Title: req.Title, Detail: req.Detail, OwnerSide: req.OwnerSide, OwnerName: req.OwnerName,
		Status: req.Status, DueOn: req.DueOn, RequirementID: req.RequirementID,
	})
	if err != nil {
		writeStoreErr(w, err, "could not update action item")
		return
	}
	a.audit(r.Context(), store.AuditEntry{
		ActorID: u.ID, ActorEmail: u.Email, POCID: pocID, Action: "action.update",
		EntityType: "action_item", EntityID: it.ID,
		Detail: map[string]any{"status": it.Status}, IP: a.clientIP(r),
	})
	writeJSON(w, http.StatusOK, publicAction(it))
}

func (a *API) deleteAction(w http.ResponseWriter, r *http.Request) {
	a.deleteThing(w, r, "action", r.PathValue("itemID"), a.store.DeleteActionItem)
}

// ---------------------------------------------------------------- weekly sync

func (a *API) weeklySync(w http.ResponseWriter, r *http.Request) {
	u, _ := userFrom(r.Context())
	sync, err := a.store.WeeklySyncView(r.Context(), u, r.PathValue("id"))
	if err != nil {
		writeStoreErr(w, err, "could not build the sync view")
		return
	}
	demos := func(ds []store.DemoEvent) []map[string]any {
		out := make([]map[string]any, 0, len(ds))
		for _, d := range ds {
			out = append(out, publicDemo(d))
		}
		return out
	}
	actions := func(as []store.ActionItem) []map[string]any {
		out := make([]map[string]any, 0, len(as))
		for _, x := range as {
			out = append(out, publicAction(x))
		}
		return out
	}
	awaiting := make([]map[string]any, 0, len(sync.AwaitingConfirmation))
	for _, req := range sync.AwaitingConfirmation {
		awaiting = append(awaiting, PublicRequirement(u, req))
	}

	writeJSON(w, http.StatusOK, map[string]any{
		"upcoming_demos":        demos(sync.Upcoming),
		"recently_delivered":    demos(sync.RecentlyDelivered),
		"overdue_items":         actions(sync.OverdueItems),
		"open_items":            actions(sync.OpenItems),
		"blocked_items":         actions(sync.BlockedItems),
		"awaiting_confirmation": awaiting,
	})
}
