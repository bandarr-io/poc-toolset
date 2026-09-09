package httpapi

import (
	"encoding/json"
	"net/http"
	"strconv"
	"time"

	"github.com/bandarr-io/poc-toolset/internal/store"
)

// scorecard returns the engagement's numbers, computed on every request.
//
// This is deliberately a server-side aggregate rather than something the client
// derives from the rows it happens to have loaded: it stays correct under
// filtering and paging, and step 7's PDF report reads the same numbers.
func (a *API) scorecard(w http.ResponseWriter, r *http.Request) {
	u, _ := userFrom(r.Context())
	sc, err := a.store.Scorecard(r.Context(), u, r.PathValue("id"))
	if err != nil {
		writeStoreErr(w, err, "could not compute scorecard")
		return
	}

	sections := make([]map[string]any, 0, len(sc.Sections))
	for _, s := range sc.Sections {
		sections = append(sections, map[string]any{
			"section_id": s.SectionID, "name": s.Name, "position": s.Position,
			"total": s.Total, "fit_meets": s.FitMeets, "demonstrated": s.Demonstrated,
			"confirmed": s.Confirmed, "rejected": s.Rejected, "reviewed": s.Reviewed,
		})
	}
	teams := make([]map[string]any, 0, len(sc.ByTeam))
	for _, t := range sc.ByTeam {
		teams = append(teams, map[string]any{
			"code": t.Code, "name": t.Name, "total": t.Total, "confirmed": t.Confirmed,
		})
	}

	writeJSON(w, http.StatusOK, map[string]any{
		"totals": map[string]any{
			"requirements": sc.Total, "fit_meets": sc.FitMeets,
			"demonstrated": sc.Demonstrated, "confirmed": sc.Confirmed,
			"rejected": sc.Rejected, "reviewed": sc.Reviewed,
		},
		"universal": map[string]any{
			"total": sc.UniversalTotal, "confirmed": sc.UniversalConfirmed,
			"demonstrated": sc.UniversalDemonstrated, "verdict": sc.Verdict,
		},
		"sections":    sections,
		"by_priority": sc.ByPriority,
		"by_team":     teams,
	})
}

// ---------------------------------------------------------------- comments

func publicComment(c store.Comment) map[string]any {
	out := map[string]any{
		"id": c.ID, "body": c.Body,
		"author_name": c.AuthorName, "author_email": c.AuthorEmail,
		"created_at": c.CreatedAt,
	}
	if c.RequirementID.Valid {
		out["requirement_id"] = c.RequirementID.String
	} else {
		out["requirement_id"] = nil
	}
	if c.QuestionID.Valid {
		out["question_id"] = c.QuestionID.String
	} else {
		out["question_id"] = nil
	}
	if c.AuthorID.Valid {
		out["author_id"] = c.AuthorID.String
	} else {
		out["author_id"] = nil
	}
	return out
}

func (a *API) listComments(w http.ResponseWriter, r *http.Request) {
	u, _ := userFrom(r.Context())
	// ?requirement_id= or ?question_id= narrows to one thread; absent returns
	// the whole engagement.
	cs, err := a.store.ListComments(r.Context(), u, r.PathValue("id"),
		r.URL.Query().Get("requirement_id"), r.URL.Query().Get("question_id"))
	if err != nil {
		writeStoreErr(w, err, "could not list comments")
		return
	}
	out := make([]map[string]any, 0, len(cs))
	for _, c := range cs {
		out = append(out, publicComment(c))
	}
	writeJSON(w, http.StatusOK, map[string]any{"comments": out})
}

type commentReq struct {
	RequirementID string `json:"requirement_id"`
	QuestionID    string `json:"question_id"`
	Body          string `json:"body"`
}

func (a *API) addComment(w http.ResponseWriter, r *http.Request) {
	u, _ := userFrom(r.Context())
	var req commentReq
	if err := decode(r, &req); err != nil {
		writeErr(w, http.StatusBadRequest, errBadInput.Error())
		return
	}
	pocID := r.PathValue("id")
	c, err := a.store.AddComment(r.Context(), u, pocID, req.RequirementID, req.QuestionID, req.Body)
	if err != nil {
		writeStoreErr(w, err, "could not post comment")
		return
	}
	a.audit(r.Context(), store.AuditEntry{
		ActorID: u.ID, ActorEmail: u.Email, POCID: pocID, Action: "comment.create",
		EntityType: "comment", EntityID: c.ID,
		Detail: map[string]any{"requirement_id": req.RequirementID, "question_id": req.QuestionID},
		IP:     a.clientIP(r),
	})
	writeJSON(w, http.StatusCreated, publicComment(c))
}

func (a *API) deleteComment(w http.ResponseWriter, r *http.Request) {
	u, _ := userFrom(r.Context())
	pocID := r.PathValue("id")
	if err := a.store.DeleteComment(r.Context(), u, pocID, r.PathValue("commentID")); err != nil {
		writeStoreErr(w, err, "could not delete comment")
		return
	}
	a.audit(r.Context(), store.AuditEntry{
		ActorID: u.ID, ActorEmail: u.Email, POCID: pocID, Action: "comment.delete",
		EntityType: "comment", EntityID: r.PathValue("commentID"), IP: a.clientIP(r),
	})
	w.WriteHeader(http.StatusNoContent)
}

// activity returns recent audit events for the engagement -- the "what moved
// since last week" feed. Staff only, enforced in the store as well.
func (a *API) activity(w http.ResponseWriter, r *http.Request) {
	u, _ := userFrom(r.Context())
	days := 7
	if v := r.URL.Query().Get("days"); v != "" {
		if n, err := strconv.Atoi(v); err == nil && n >= 1 && n <= 90 {
			days = n
		}
	}
	events, err := a.store.ListActivity(r.Context(), u, r.PathValue("id"),
		time.Now().AddDate(0, 0, -days))
	if err != nil {
		writeStoreErr(w, err, "could not load activity")
		return
	}
	out := make([]map[string]any, 0, len(events))
	for _, e := range events {
		var detail map[string]any
		_ = json.Unmarshal(e.Detail, &detail)
		out = append(out, map[string]any{
			"occurred_at": e.OccurredAt,
			"actor":       e.ActorEmail,
			"action":      e.Action,
			"entity_type": e.EntityType,
			"detail":      detail,
		})
	}
	writeJSON(w, http.StatusOK, map[string]any{"events": out, "days": days})
}

// insights is the staff-only cross-engagement aggregate. Like the scorecard
// it is computed server-side; the client never derives numbers from rows.
func (a *API) insights(w http.ResponseWriter, r *http.Request) {
	u, _ := userFrom(r.Context())
	in, err := a.store.InsightsFor(r.Context(), u)
	if err != nil {
		writeStoreErr(w, err, "could not compute insights")
		return
	}
	writeJSON(w, http.StatusOK, in)
}
