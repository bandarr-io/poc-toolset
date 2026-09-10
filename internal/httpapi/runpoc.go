package httpapi

import (
	"database/sql"
	"net/http"

	"github.com/bandarr-io/poc-toolset/internal/store"
)

func publicMeeting(d store.Meeting) map[string]any {
	attendees := make([]map[string]any, 0, len(d.Attendees))
	for _, at := range d.Attendees {
		one := map[string]any{
			"id": at.ID, "name": at.Name, "email": at.Email,
			"role": at.Role, "org_side": at.OrgSide,
		}
		if at.StakeholderID.Valid {
			one["stakeholder_id"] = at.StakeholderID.String
		} else {
			one["stakeholder_id"] = nil
		}
		attendees = append(attendees, one)
	}
	out := map[string]any{
		"id": d.ID, "title": d.Title, "kind": d.Kind, "internal_only": d.InternalOnly,
		"duration_mins": d.DurationMins,
		"status":        d.Status, "location": d.Location, "notes": d.Notes,
		"requirement_ids": orEmpty(d.RequirementIDs),
		"attendees":       attendees,
		// The count the SA actually asks for. Derived, never stored.
		"attendee_count": len(d.Attendees),
	}
	if d.SeriesID.Valid {
		out["series_id"] = d.SeriesID.String
	} else {
		out["series_id"] = nil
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

// PublicQuestion is the single door elastic_only_notes leaves through on a
// question, taking the viewer for the same reason PublicRequirement does: the
// rule lives in one function rather than at every call site.
func PublicQuestion(viewer store.User, q store.Question) map[string]any {
	out := map[string]any{
		"id": q.ID, "question": q.Question, "context": q.Context, "answer": q.Answer,
		"owner_side": q.OwnerSide, "status": q.Status, "position": q.Position,
		"answered_by_name": q.AnsweredByName,
		"updated_at":       q.UpdatedAt,
	}
	if q.DueOn.Valid {
		out["due_on"] = q.DueOn.Time.Format("2006-01-02")
	} else {
		out["due_on"] = nil
	}
	if q.AnsweredAt.Valid {
		out["answered_at"] = q.AnsweredAt.Time
	} else {
		out["answered_at"] = nil
	}
	if q.RequirementID.Valid {
		out["requirement_id"] = q.RequirementID.String
	} else {
		out["requirement_id"] = nil
	}
	if viewer.Role.IsElastic() {
		out["elastic_only_notes"] = q.ElasticOnlyNotes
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

// ---------------------------------------------------------------- meetings

func (a *API) listMeetings(w http.ResponseWriter, r *http.Request) {
	u, _ := userFrom(r.Context())
	ds, err := a.store.ListMeetings(r.Context(), u, r.PathValue("id"))
	if err != nil {
		writeStoreErr(w, err, "could not list meetings")
		return
	}
	out := make([]map[string]any, 0, len(ds))
	for _, d := range ds {
		out = append(out, publicMeeting(d))
	}
	writeJSON(w, http.StatusOK, map[string]any{"meetings": out})
}

func (a *API) createMeeting(w http.ResponseWriter, r *http.Request) {
	u, _ := userFrom(r.Context())
	var req struct {
		Title string `json:"title"`
		Kind  string `json:"kind"`
	}
	if err := decode(r, &req); err != nil {
		writeErr(w, http.StatusBadRequest, errBadInput.Error())
		return
	}
	pocID := r.PathValue("id")
	d, err := a.store.CreateMeeting(r.Context(), u, pocID, req.Title, req.Kind)
	if err != nil {
		writeStoreErr(w, err, "could not create meeting")
		return
	}
	a.audit(r.Context(), store.AuditEntry{
		ActorID: u.ID, ActorEmail: u.Email, POCID: pocID, Action: "meeting.create",
		EntityType: "meeting", EntityID: d.ID,
		Detail: map[string]any{"title": d.Title, "kind": d.Kind}, IP: a.clientIP(r),
	})
	writeJSON(w, http.StatusCreated, publicMeeting(d))
}

type patchMeetingReq struct {
	Title          *string   `json:"title"`
	Kind           *string   `json:"kind"`
	InternalOnly   *bool     `json:"internal_only"`
	ScheduledFor   *string   `json:"scheduled_for"`
	DurationMins   *int      `json:"duration_mins"`
	Status         *string   `json:"status"`
	Location       *string   `json:"location"`
	Notes          *string   `json:"notes"`
	RequirementIDs *[]string `json:"requirement_ids"`
}

func (a *API) patchMeeting(w http.ResponseWriter, r *http.Request) {
	u, _ := userFrom(r.Context())
	var req patchMeetingReq
	if err := decode(r, &req); err != nil {
		writeErr(w, http.StatusBadRequest, errBadInput.Error())
		return
	}
	pocID := r.PathValue("id")
	d, err := a.store.UpdateMeeting(r.Context(), u, pocID, r.PathValue("meetingID"), store.MeetingInput{
		Title: req.Title, Kind: req.Kind, InternalOnly: req.InternalOnly,
		ScheduledFor: req.ScheduledFor, DurationMins: req.DurationMins,
		Status: req.Status, Location: req.Location, Notes: req.Notes,
		RequirementIDs: req.RequirementIDs,
	})
	if err != nil {
		writeStoreErr(w, err, "could not update meeting")
		return
	}
	// Only a delivered demo moves the scorecard, so only that combination
	// earns the distinct audit action and the per-requirement lines.
	delivered := req.Status != nil && *req.Status == "delivered" && d.Kind == "demo"
	action := "meeting.update"
	if delivered {
		action = "demo.delivered"
	}
	a.audit(r.Context(), store.AuditEntry{
		ActorID: u.ID, ActorEmail: u.Email, POCID: pocID, Action: action,
		EntityType: "meeting", EntityID: d.ID,
		Detail: map[string]any{"requirements": len(d.RequirementIDs), "kind": d.Kind}, IP: a.clientIP(r),
	})
	if delivered {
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
	writeJSON(w, http.StatusOK, publicMeeting(d))
}

func (a *API) deleteMeeting(w http.ResponseWriter, r *http.Request) {
	a.deleteThing(w, r, "meeting", r.PathValue("meetingID"), a.store.DeleteMeeting)
}

func (a *API) putAttendees(w http.ResponseWriter, r *http.Request) {
	u, _ := userFrom(r.Context())
	var req struct {
		Attendees []struct {
			// Either a roster reference, which supplies everything else, or a
			// name for somebody who was not on the list.
			StakeholderID string `json:"stakeholder_id"`
			Name          string `json:"name"`
			Email         string `json:"email"`
			Role          string `json:"role"`
			OrgSide       string `json:"org_side"`
		} `json:"attendees"`
	}
	if err := decode(r, &req); err != nil {
		writeErr(w, http.StatusBadRequest, errBadInput.Error())
		return
	}
	in := make([]store.Attendee, 0, len(req.Attendees))
	for _, at := range req.Attendees {
		in = append(in, store.Attendee{
			Name: at.Name, Email: at.Email, Role: at.Role, OrgSide: at.OrgSide,
			StakeholderID: sql.NullString{
				String: at.StakeholderID, Valid: at.StakeholderID != "",
			},
		})
	}
	pocID := r.PathValue("id")
	d, err := a.store.SetAttendees(r.Context(), u, pocID, r.PathValue("meetingID"), in)
	if err != nil {
		writeStoreErr(w, err, "could not set attendees")
		return
	}
	a.audit(r.Context(), store.AuditEntry{
		ActorID: u.ID, ActorEmail: u.Email, POCID: pocID, Action: "meeting.attendees",
		EntityType: "meeting", EntityID: d.ID,
		Detail: map[string]any{"count": len(d.Attendees)}, IP: a.clientIP(r),
	})
	writeJSON(w, http.StatusOK, publicMeeting(d))
}

// ---------------------------------------------------------------- questions

func (a *API) listQuestions(w http.ResponseWriter, r *http.Request) {
	u, _ := userFrom(r.Context())
	qs, err := a.store.ListQuestions(r.Context(), u, r.PathValue("id"))
	if err != nil {
		writeStoreErr(w, err, "could not list questions")
		return
	}
	out := make([]map[string]any, 0, len(qs))
	for _, q := range qs {
		out = append(out, PublicQuestion(u, q))
	}
	writeJSON(w, http.StatusOK, map[string]any{"questions": out})
}

func (a *API) createQuestion(w http.ResponseWriter, r *http.Request) {
	u, _ := userFrom(r.Context())
	var req struct {
		Question string `json:"question"`
	}
	if err := decode(r, &req); err != nil {
		writeErr(w, http.StatusBadRequest, errBadInput.Error())
		return
	}
	pocID := r.PathValue("id")
	q, err := a.store.CreateQuestion(r.Context(), u, pocID, req.Question)
	if err != nil {
		writeStoreErr(w, err, "could not create question")
		return
	}
	a.audit(r.Context(), store.AuditEntry{
		ActorID: u.ID, ActorEmail: u.Email, POCID: pocID, Action: "question.create",
		EntityType: "question", EntityID: q.ID,
		Detail: map[string]any{"question": q.Question}, IP: a.clientIP(r),
	})
	writeJSON(w, http.StatusCreated, PublicQuestion(u, q))
}

type patchQuestionReq struct {
	Question         *string `json:"question"`
	Context          *string `json:"context"`
	Answer           *string `json:"answer"`
	ElasticOnlyNotes *string `json:"elastic_only_notes"`
	OwnerSide        *string `json:"owner_side"`
	Status           *string `json:"status"`
	DueOn            *string `json:"due_on"`
	RequirementID    *string `json:"requirement_id"`
	Position         *int    `json:"position"`
}

func (a *API) patchQuestion(w http.ResponseWriter, r *http.Request) {
	u, _ := userFrom(r.Context())
	var req patchQuestionReq
	if err := decode(r, &req); err != nil {
		writeErr(w, http.StatusBadRequest, errBadInput.Error())
		return
	}
	pocID := r.PathValue("id")
	q, err := a.store.UpdateQuestion(r.Context(), u, pocID, r.PathValue("questionID"), store.QuestionInput{
		Question: req.Question, Context: req.Context, Answer: req.Answer,
		ElasticOnlyNotes: req.ElasticOnlyNotes, OwnerSide: req.OwnerSide, Status: req.Status,
		DueOn: req.DueOn, RequirementID: req.RequirementID, Position: req.Position,
	})
	if err != nil {
		writeStoreErr(w, err, "could not update question")
		return
	}
	a.audit(r.Context(), store.AuditEntry{
		ActorID: u.ID, ActorEmail: u.Email, POCID: pocID, Action: "question.update",
		EntityType: "question", EntityID: q.ID,
		Detail: map[string]any{"status": q.Status}, IP: a.clientIP(r),
	})
	writeJSON(w, http.StatusOK, PublicQuestion(u, q))
}

// answerQuestion is the path a customer may take: it reaches the answer and
// the status, never the question itself.
func (a *API) answerQuestion(w http.ResponseWriter, r *http.Request) {
	u, _ := userFrom(r.Context())
	var req struct {
		Answer string `json:"answer"`
		Status string `json:"status"`
	}
	if err := decode(r, &req); err != nil {
		writeErr(w, http.StatusBadRequest, errBadInput.Error())
		return
	}
	pocID := r.PathValue("id")
	q, err := a.store.AnswerQuestion(r.Context(), u, pocID, r.PathValue("questionID"), req.Answer, req.Status)
	if err != nil {
		writeStoreErr(w, err, "could not answer the question")
		return
	}
	a.audit(r.Context(), store.AuditEntry{
		ActorID: u.ID, ActorEmail: u.Email, POCID: pocID, Action: "question.answer",
		EntityType: "question", EntityID: q.ID,
		Detail: map[string]any{"status": q.Status}, IP: a.clientIP(r),
	})
	writeJSON(w, http.StatusOK, PublicQuestion(u, q))
}

func (a *API) deleteQuestion(w http.ResponseWriter, r *http.Request) {
	a.deleteThing(w, r, "question", r.PathValue("questionID"), a.store.DeleteQuestion)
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
	demos := func(ds []store.Meeting) []map[string]any {
		out := make([]map[string]any, 0, len(ds))
		for _, d := range ds {
			out = append(out, publicMeeting(d))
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
	unanswered := make([]map[string]any, 0, len(sync.UnansweredQuestions))
	for _, q := range sync.UnansweredQuestions {
		unanswered = append(unanswered, PublicQuestion(u, q))
	}

	writeJSON(w, http.StatusOK, map[string]any{
		"upcoming_demos":        demos(sync.Upcoming),
		"recently_delivered":    demos(sync.RecentlyDelivered),
		"overdue_items":         actions(sync.OverdueItems),
		"open_items":            actions(sync.OpenItems),
		"blocked_items":         actions(sync.BlockedItems),
		"unanswered_questions":  unanswered,
		"awaiting_confirmation": awaiting,
	})
}
