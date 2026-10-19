package httpapi

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"regexp"
	"strings"
	"time"

	"github.com/bandarr-io/poc-toolset/internal/store"
	"github.com/bandarr-io/poc-toolset/internal/twenty"
)

// The Twenty CRM integration. Everything here is staff-only: the routes are
// gated to Elastic roles and the store checks again. An engagement links to
// one technicalEvaluation, and every read and import goes through that
// evaluation's opportunity, so a record from another deal can never be pulled
// into this engagement by id -- each handler re-reads the linked context and
// refuses ids that are not in it.
//
// Nothing from Twenty is stored wholesale. Importing creates an ordinary
// local row through the normal store functions (the SA chooses each one),
// and transcripts are read to draft criteria and then dropped.

// SetCRM turns the Twenty integration on. Nil (the default) means the
// feature does not exist: the routes answer 503 and the UI hides itself.
func (a *API) SetCRM(c twenty.CRM) { a.crm = c }

func (a *API) twentyStatus(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, map[string]bool{"enabled": a.crm != nil})
}

func (a *API) requireCRM(w http.ResponseWriter) bool {
	if a.crm == nil {
		writeErr(w, http.StatusServiceUnavailable, "the Twenty integration is not configured")
		return false
	}
	return true
}

// isStoreErr reports whether err is one of the store's access sentinels,
// which must be answered as the store would (404 for out of scope), not as a
// Twenty outage.
func isStoreErr(err error) bool {
	return errors.Is(err, store.ErrNotFound) || errors.Is(err, store.ErrNotAllowed) ||
		errors.Is(err, store.ErrLocked) || errors.Is(err, store.ErrConflict)
}

func writeCRMErr(w http.ResponseWriter, err error) {
	if errors.Is(err, twenty.ErrNotFound) {
		writeErr(w, http.StatusNotFound, "that evaluation is not in Twenty")
		return
	}
	slog.Error("twenty", "err", err)
	writeErr(w, http.StatusBadGateway, "Twenty did not answer: "+err.Error())
}

func (a *API) twentySearch(w http.ResponseWriter, r *http.Request) {
	if !a.requireCRM(w) {
		return
	}
	// An empty q lists every evaluation, so the picker can show them all
	// before anything is typed and narrow the list locally per keystroke.
	q := strings.TrimSpace(r.URL.Query().Get("q"))
	hits, err := a.crm.SearchEvaluations(r.Context(), q)
	if err != nil {
		writeCRMErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"evaluations": hits})
}

// linkedContext loads the engagement's link and, when there is one, the
// live Twenty context behind it.
func (a *API) linkedContext(ctx context.Context, u store.User, pocID string) (store.TwentyLink, *twenty.Context, error) {
	link, err := a.store.POCTwentyLink(ctx, u, pocID)
	if err != nil || link.EvaluationID == "" {
		return link, nil, err
	}
	cx, err := a.crm.Context(ctx, link.EvaluationID)
	if err != nil {
		return link, nil, err
	}
	return link, &cx, nil
}

// getTwenty returns the link, the live context, and what has already been
// imported, in one call so the panel renders from a single request.
func (a *API) getTwenty(w http.ResponseWriter, r *http.Request) {
	if !a.requireCRM(w) {
		return
	}
	u, _ := userFrom(r.Context())
	pocID := r.PathValue("id")
	link, err := a.store.POCTwentyLink(r.Context(), u, pocID)
	if err != nil {
		writeStoreErr(w, err, "could not load the Twenty link")
		return
	}
	out := map[string]any{
		"evaluation_id": link.EvaluationID, "evaluation_name": link.EvaluationName,
		"context": nil, "imports": []any{},
	}
	if link.EvaluationID == "" {
		writeJSON(w, http.StatusOK, out)
		return
	}
	imps, err := a.store.TwentyImports(r.Context(), u, pocID)
	if err != nil {
		writeStoreErr(w, err, "could not load imports")
		return
	}
	list := make([]map[string]string, 0, len(imps))
	for _, i := range imps {
		list = append(list, map[string]string{
			"twenty_kind": i.TwentyKind, "twenty_id": i.TwentyID,
			"local_kind": i.LocalKind, "local_id": i.LocalID,
		})
	}
	out["imports"] = list
	cx, err := a.crm.Context(r.Context(), link.EvaluationID)
	if err != nil {
		// The link still renders, so the SA can see what it points at and
		// relink if the evaluation was deleted in Twenty.
		out["error"] = "Twenty did not answer: " + err.Error()
		if errors.Is(err, twenty.ErrNotFound) {
			out["error"] = "The linked evaluation no longer exists in Twenty."
		}
		writeJSON(w, http.StatusOK, out)
		return
	}
	// Sizes let the panel keep a draft's selection under the limit. Only
	// calls whose text is actually loaded count as having a transcript; a
	// failure here costs the sizes, not the panel.
	ids := []string{}
	for _, c := range cx.Calls {
		if c.HasTranscript {
			ids = append(ids, c.ID)
		}
	}
	if sizes, err := a.crm.TranscriptSizes(r.Context(), ids); err != nil {
		slog.Warn("twenty: transcript sizes", "err", err)
	} else {
		for i := range cx.Calls {
			cx.Calls[i].TranscriptChars = sizes[cx.Calls[i].ID]
			cx.Calls[i].HasTranscript = sizes[cx.Calls[i].ID] > 0
		}
	}
	out["context"] = cx
	out["draft_limit"] = maxDraftChars
	writeJSON(w, http.StatusOK, out)
}

func (a *API) setTwenty(w http.ResponseWriter, r *http.Request) {
	if !a.requireCRM(w) {
		return
	}
	u, _ := userFrom(r.Context())
	pocID := r.PathValue("id")
	var req struct {
		EvaluationID string `json:"evaluation_id"`
	}
	if err := decode(r, &req); err != nil {
		writeErr(w, http.StatusBadRequest, errBadInput.Error())
		return
	}
	link := store.TwentyLink{EvaluationID: strings.TrimSpace(req.EvaluationID)}
	if link.EvaluationID != "" {
		// Never store an id Twenty does not recognize, and take the name from
		// Twenty rather than the client.
		ev, err := a.crm.Evaluation(r.Context(), link.EvaluationID)
		if err != nil {
			writeCRMErr(w, err)
			return
		}
		link.EvaluationName = ev.Name
	}
	if err := a.store.SetPOCTwentyLink(r.Context(), u, pocID, link); err != nil {
		writeStoreErr(w, err, "could not set the Twenty link")
		return
	}
	action := "poc.twenty.set"
	if link.EvaluationID == "" {
		action = "poc.twenty.clear"
	}
	a.audit(r.Context(), store.AuditEntry{
		ActorID: u.ID, ActorEmail: u.Email, POCID: pocID, Action: action,
		EntityType: "poc", EntityID: pocID,
		Detail: map[string]any{"evaluation_id": link.EvaluationID}, IP: a.clientIP(r),
	})
	writeJSON(w, http.StatusOK, map[string]string{
		"evaluation_id": link.EvaluationID, "evaluation_name": link.EvaluationName,
	})
}

// meetingKind maps Twenty's engagement types onto Touchstone's meeting kinds.
// Only a Twenty "Demo" becomes a demo, because a delivered demo is what
// stamps demonstrated_on -- a POC working session is not a demonstration.
func meetingKind(c twenty.Call) string {
	switch c.Type {
	case "DEMO":
		return "demo"
	case "TECHNICAL_DISCOVERY":
		return "discovery"
	case "WORKSHOP", "ENABLEMENT", "ARCHITECTURE_REVIEW":
		return "workshop"
	case "POC_SESSION":
		if strings.Contains(strings.ToLower(c.Name), "office hours") {
			return "office_hours"
		}
		return "workshop"
	default: // SIZING, RFP, OTHER, unset
		return "checkpoint"
	}
}

var spaceRun = regexp.MustCompile(`\s+`)

// capabilityFrom shortens a claim to a scorecard-sized statement. The whole
// claim, often with a verbatim quote, goes to the Elastic-only notes.
func capabilityFrom(name string) string {
	s := spaceRun.ReplaceAllString(strings.TrimSpace(name), " ")
	if len(s) <= 160 {
		return s
	}
	cut := strings.LastIndex(s[:160], " ")
	if cut < 80 {
		cut = 160
	}
	return strings.TrimSpace(s[:cut]) + "…"
}

func humanize(enum string) string {
	if enum == "" {
		return ""
	}
	s := strings.ToLower(strings.ReplaceAll(enum, "_", " "))
	return strings.ToUpper(s[:1]) + s[1:]
}

// notOnDealErr is a Twenty id that is not in the linked evaluation's
// context: another deal's record, or one deleted since the panel loaded.
type notOnDealErr struct{ what string }

func (e notOnDealErr) Error() string { return "that " + e.what + " is not on this deal in Twenty" }

// importOne brings one Twenty record into the engagement as a local row and
// records where it came from.
//
//	person  -> stakeholder (from the deal roles)
//	call    -> meeting, internal-only, with attendees already on the roster
//	claim   -> requirement in the chosen section
//	signal  -> open question that Elastic owes
//
// What a person is to the deal (champion, detractor, influence) is Elastic's
// read of them and stays in Twenty: the roster is customer-visible, so only
// the job title travels.
//
// roster maps Twenty person ids to stakeholder ids already imported. A person
// import adds to it, so within one "add all" run the people added first are
// on the roster for the calls added after.
func (a *API) importOne(ctx context.Context, u store.User, pocID string, cx *twenty.Context,
	roster map[string]string, kind, twentyID, sectionID string) (store.TwentyImport, error) {
	imp := store.TwentyImport{TwentyKind: kind, TwentyID: twentyID}
	switch kind {
	case "person":
		var found *twenty.DealRole
		for i := range cx.Roles {
			if cx.Roles[i].Person.ID == twentyID {
				found = &cx.Roles[i]
				break
			}
		}
		if found == nil || found.Person.Name == "" {
			return imp, notOnDealErr{"person"}
		}
		p := found.Person
		side := "customer"
		if strings.HasSuffix(strings.ToLower(p.Email), "@elastic.co") {
			side = "elastic"
		}
		st, err := a.store.CreateStakeholder(ctx, u, pocID, store.StakeholderInput{
			Name: &p.Name, Email: &p.Email, Role: &p.JobTitle, OrgSide: &side,
		})
		if err != nil {
			return imp, err
		}
		imp.LocalKind, imp.LocalID = "stakeholder", st.ID
		roster[twentyID] = st.ID

	case "call":
		var found *twenty.Call
		for i := range cx.Calls {
			if cx.Calls[i].ID == twentyID {
				found = &cx.Calls[i]
				break
			}
		}
		if found == nil {
			return imp, notOnDealErr{"call"}
		}
		m, err := a.store.CreateMeeting(ctx, u, pocID, found.Name, meetingKind(*found))
		if err != nil {
			return imp, err
		}
		// Internal-only until the SA says otherwise: the CRM logs internal
		// tag-ups alongside customer calls, and a customer must not see the
		// former by default.
		yes := true
		in := store.MeetingInput{InternalOnly: &yes}
		if found.Date != "" {
			// Noon UTC keeps the calendar day stable in every US time zone.
			when := found.Date + "T12:00:00Z"
			in.ScheduledFor = &when
		}
		switch found.Status {
		case "COMPLETED":
			// Delivered on the day the call happened, not the day of the
			// import: the schedule places delivered meetings on this date.
			st := "delivered"
			in.Status = &st
			if found.Date != "" {
				day := found.Date
				in.DeliveredOn = &day
			}
		case "CANCELLED":
			st := "cancelled"
			in.Status = &st
		}
		if _, err := a.store.UpdateMeeting(ctx, u, pocID, m.ID, in); err != nil {
			return imp, err
		}
		// Attendees join only when they are already on the roster, so nobody's
		// side is guessed. The rest are visible in Twenty's list on the panel.
		var att []store.Attendee
		seen := map[string]bool{}
		for _, at := range found.Attendees {
			if sid, ok := roster[at.PersonID]; ok && at.PersonID != "" && !seen[sid] {
				seen[sid] = true
				var one store.Attendee
				one.StakeholderID.String, one.StakeholderID.Valid = sid, true
				att = append(att, one)
			}
		}
		if len(att) > 0 {
			if _, err := a.store.SetAttendees(ctx, u, pocID, m.ID, att); err != nil {
				slog.Warn("twenty import: attendees", "err", err)
			}
		}
		imp.LocalKind, imp.LocalID = "meeting", m.ID

	case "claim":
		var found *twenty.Claim
		for i := range cx.Claims {
			if cx.Claims[i].ID == twentyID {
				found = &cx.Claims[i]
				break
			}
		}
		if found == nil {
			return imp, notOnDealErr{"claim"}
		}
		if strings.TrimSpace(sectionID) == "" {
			return imp, fmt.Errorf("choose a section for the requirement")
		}
		rq, err := a.store.CreateRequirement(ctx, u, pocID, sectionID, capabilityFrom(found.Name))
		if err != nil {
			return imp, err
		}
		note := fmt.Sprintf("From Twenty capability claim (%s", humanize(found.Context))
		if found.RaisedAt != "" {
			note += ", raised " + found.RaisedAt
		}
		note += ", " + strings.ToLower(humanize(found.Status)) + "): " + found.Name
		if _, err := a.store.UpdateRequirement(ctx, u, pocID, rq.ID, store.RequirementInput{ElasticOnlyNotes: &note}); err != nil {
			return imp, err
		}
		imp.LocalKind, imp.LocalID = "requirement", rq.ID

	case "signal":
		var found *twenty.Signal
		for i := range cx.Signals {
			if cx.Signals[i].ID == twentyID {
				found = &cx.Signals[i]
				break
			}
		}
		if found == nil {
			return imp, notOnDealErr{"signal"}
		}
		q, err := a.store.CreateQuestion(ctx, u, pocID, found.Name)
		if err != nil {
			return imp, err
		}
		owner := "elastic"
		note := "From Twenty product signal"
		if found.Area != "" {
			note += " (" + found.Area + ")"
		}
		note += fmt.Sprintf(": priority to customer %s, status %s.",
			strings.ToLower(humanize(found.Priority)), strings.ToLower(humanize(found.Status)))
		if _, err := a.store.UpdateQuestion(ctx, u, pocID, q.ID, store.QuestionInput{
			OwnerSide: &owner, ElasticOnlyNotes: &note,
		}); err != nil {
			return imp, err
		}
		imp.LocalKind, imp.LocalID = "question", q.ID

	default:
		return imp, fmt.Errorf("kind must be person, call, claim, or signal")
	}

	if err := a.store.RecordTwentyImport(ctx, u, pocID, imp); err != nil {
		// The row exists; failing to remember its origin only costs the
		// "already added" marker, so do not fail the import over it.
		slog.Warn("twenty import: record", "err", err)
	}
	return imp, nil
}

// importState reads what is already imported: the set of Twenty records, and
// the person-to-stakeholder roster calls use for attendance.
func (a *API) importState(ctx context.Context, u store.User, pocID string) (map[string]bool, map[string]string, error) {
	imps, err := a.store.TwentyImports(ctx, u, pocID)
	if err != nil {
		return nil, nil, err
	}
	done, roster := map[string]bool{}, map[string]string{}
	for _, i := range imps {
		done[i.TwentyKind+":"+i.TwentyID] = true
		if i.TwentyKind == "person" {
			roster[i.TwentyID] = i.LocalID
		}
	}
	return done, roster, nil
}

func writeImportErr(w http.ResponseWriter, err error) {
	var nd notOnDealErr
	switch {
	case errors.As(err, &nd):
		writeErr(w, http.StatusNotFound, err.Error())
	default:
		writeStoreErr(w, err, "could not add it")
	}
}

func (a *API) importTwenty(w http.ResponseWriter, r *http.Request) {
	if !a.requireCRM(w) {
		return
	}
	u, _ := userFrom(r.Context())
	pocID := r.PathValue("id")
	var req struct {
		Kind      string `json:"kind"`
		TwentyID  string `json:"twenty_id"`
		SectionID string `json:"section_id"`
	}
	if err := decode(r, &req); err != nil {
		writeErr(w, http.StatusBadRequest, errBadInput.Error())
		return
	}
	link, cx, err := a.linkedContext(r.Context(), u, pocID)
	if err != nil {
		writeTwentyOrStoreErr(w, err)
		return
	}
	if cx == nil {
		writeErr(w, http.StatusBadRequest, "link a Twenty evaluation first")
		return
	}
	_, roster, err := a.importState(r.Context(), u, pocID)
	if err != nil {
		writeStoreErr(w, err, "not found")
		return
	}
	imp, err := a.importOne(r.Context(), u, pocID, cx, roster, req.Kind, req.TwentyID, req.SectionID)
	if err != nil {
		writeImportErr(w, err)
		return
	}
	a.audit(r.Context(), store.AuditEntry{
		ActorID: u.ID, ActorEmail: u.Email, POCID: pocID, Action: "twenty.import",
		EntityType: imp.LocalKind, EntityID: imp.LocalID,
		Detail: map[string]any{"twenty_kind": imp.TwentyKind, "twenty_id": imp.TwentyID, "evaluation_id": link.EvaluationID},
		IP:     a.clientIP(r),
	})
	writeJSON(w, http.StatusCreated, map[string]string{"id": imp.LocalID})
}

// importAllTwenty adds every record of one kind that is not already added,
// from a single read of the linked context -- one Twenty round trip for the
// lot, where the browser adding them one by one would run past Twenty's
// 100-requests-a-minute limit on a large deal. Each row still goes through
// importOne and the normal store functions. A permission or lock error stops
// the run (it would fail every row the same way); any other failure is
// reported per row and the rest continue.
func (a *API) importAllTwenty(w http.ResponseWriter, r *http.Request) {
	if !a.requireCRM(w) {
		return
	}
	u, _ := userFrom(r.Context())
	pocID := r.PathValue("id")
	var req struct {
		Kind      string `json:"kind"`
		SectionID string `json:"section_id"`
	}
	if err := decode(r, &req); err != nil {
		writeErr(w, http.StatusBadRequest, errBadInput.Error())
		return
	}
	link, cx, err := a.linkedContext(r.Context(), u, pocID)
	if err != nil {
		writeTwentyOrStoreErr(w, err)
		return
	}
	if cx == nil {
		writeErr(w, http.StatusBadRequest, "link a Twenty evaluation first")
		return
	}
	done, roster, err := a.importState(r.Context(), u, pocID)
	if err != nil {
		writeStoreErr(w, err, "not found")
		return
	}

	type item struct{ id, name string }
	var items []item
	switch req.Kind {
	case "person":
		seen := map[string]bool{}
		for _, ro := range cx.Roles {
			// One person can hold two roles on a deal; they are one stakeholder.
			if ro.Person.ID != "" && ro.Person.Name != "" && !seen[ro.Person.ID] {
				seen[ro.Person.ID] = true
				items = append(items, item{ro.Person.ID, ro.Person.Name})
			}
		}
	case "call":
		for _, c := range cx.Calls {
			items = append(items, item{c.ID, c.Name})
		}
	case "claim":
		if strings.TrimSpace(req.SectionID) == "" {
			writeErr(w, http.StatusBadRequest, "choose a section for the requirements")
			return
		}
		for _, c := range cx.Claims {
			items = append(items, item{c.ID, c.Name})
		}
	case "signal":
		for _, s := range cx.Signals {
			items = append(items, item{s.ID, s.Name})
		}
	default:
		writeErr(w, http.StatusBadRequest, "kind must be person, call, claim, or signal")
		return
	}

	type failure struct {
		Name  string `json:"name"`
		Error string `json:"error"`
	}
	added, skipped := []string{}, 0
	failed := []failure{}
	for _, it := range items {
		if done[req.Kind+":"+it.id] {
			skipped++
			continue
		}
		imp, err := a.importOne(r.Context(), u, pocID, cx, roster, req.Kind, it.id, req.SectionID)
		if err != nil {
			if isStoreErr(err) {
				// Permission or lock: every remaining row would fail the same way.
				if len(added) > 0 {
					a.auditImportAll(r, u, pocID, link.EvaluationID, req.Kind, added)
				}
				writeStoreErr(w, err, "could not add them")
				return
			}
			failed = append(failed, failure{it.name, err.Error()})
			continue
		}
		added = append(added, imp.LocalID)
	}
	if len(added) > 0 {
		a.auditImportAll(r, u, pocID, link.EvaluationID, req.Kind, added)
	}
	writeJSON(w, http.StatusOK, map[string]any{"added": len(added), "skipped": skipped, "failed": failed})
}

func (a *API) auditImportAll(r *http.Request, u store.User, pocID, evaluationID, kind string, localIDs []string) {
	a.audit(r.Context(), store.AuditEntry{
		ActorID: u.ID, ActorEmail: u.Email, POCID: pocID, Action: "twenty.import_all",
		EntityType: "poc", EntityID: pocID,
		Detail: map[string]any{"twenty_kind": kind, "count": len(localIDs), "local_ids": localIDs, "evaluation_id": evaluationID},
		IP:     a.clientIP(r),
	})
}

// twentyWriteback stamps the linked evaluation when an engagement closes:
// the actual end date, and the outcome when the verdict is settled. It never
// overwrites a value already in Twenty -- an outcome typed there by hand
// ("Abandoned by customer") is a judgment this app cannot second-guess -- and
// a pending or undefined verdict writes no outcome at all, because unknown
// beats a guessed value. Like audit, a failure here is logged and never fails
// the status change that triggered it.
func (a *API) twentyWriteback(ctx context.Context, u store.User, p store.POC, ip string) {
	if a.crm == nil || p.IsTemplate {
		return
	}
	link, err := a.store.POCTwentyLink(ctx, u, p.ID)
	if err != nil || link.EvaluationID == "" {
		return
	}
	ctx, cancel := context.WithTimeout(ctx, 20*time.Second)
	defer cancel()

	detail := map[string]any{"evaluation_id": link.EvaluationID}
	defer func() {
		a.audit(ctx, store.AuditEntry{
			ActorID: u.ID, ActorEmail: u.Email, POCID: p.ID, Action: "twenty.writeback",
			EntityType: "poc", EntityID: p.ID, Detail: detail, IP: ip,
		})
	}()

	ev, err := a.crm.Evaluation(ctx, link.EvaluationID)
	if err != nil {
		slog.Error("twenty writeback: read evaluation", "poc", p.ID, "err", err)
		detail["error"] = err.Error()
		return
	}
	sc, err := a.store.Scorecard(ctx, u, p.ID)
	if err != nil {
		slog.Error("twenty writeback: scorecard", "poc", p.ID, "err", err)
		detail["error"] = err.Error()
		return
	}
	detail["verdict"] = sc.Verdict

	var wb twenty.Writeback
	if ev.ActualEndDate == "" && p.ClosedOn.Valid {
		wb.ActualEndDate = p.ClosedOn.Time.Format("2006-01-02")
	} else if ev.ActualEndDate != "" {
		detail["kept_actual_end_date"] = ev.ActualEndDate
	}
	if ev.Outcome == "" {
		switch sc.Verdict {
		case "pass":
			wb.Outcome = "CRITERIA_MET"
		case "fail":
			wb.Outcome = "CRITERIA_NOT_MET"
		}
	} else {
		detail["kept_outcome"] = ev.Outcome
	}
	detail["outcome"], detail["actual_end_date"] = wb.Outcome, wb.ActualEndDate
	if wb.Outcome == "" && wb.ActualEndDate == "" {
		return
	}
	if err := a.crm.RecordOutcome(ctx, link.EvaluationID, wb); err != nil {
		slog.Error("twenty writeback", "poc", p.ID, "err", err)
		detail["error"] = err.Error()
	}
}
