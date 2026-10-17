package httpapi

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
	"time"

	"github.com/bandarr-io/poc-toolset/internal/store"
)

// The copilot endpoints. All staff-only, all absent when no AI client is
// configured. Two capabilities, deliberately narrow:
//
//   - draft: turn pasted prose (an RFP section, discovery-call notes) into
//     PROPOSED sections, requirements, and use cases. Nothing is written
//     here -- the SA reviews and accepts through the normal create APIs, so
//     every row that lands went through a person and the usual authz.
//   - brief: a BLUF-style risk readout computed from the engagement's live
//     data. Generated on demand, stored nowhere.

func (a *API) aiStatus(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, map[string]bool{"enabled": a.ai != nil})
}

// DraftProposal is what the model must produce and what the UI reviews.
type DraftProposal struct {
	Sections []struct {
		Name         string `json:"name"`
		Requirements []struct {
			Capability     string `json:"capability"`
			Description    string `json:"description"`
			Priority       string `json:"priority"`
			KeyRequirement bool   `json:"key_requirement"`
			// Evidence is filled only by the transcript draft: where in which
			// call the customer said it. It is Elastic-only on acceptance.
			Evidence []DraftEvidence `json:"evidence,omitempty"`
		} `json:"requirements"`
	} `json:"sections"`
	UseCases []struct {
		Name        string          `json:"name"`
		Description string          `json:"description"`
		Evidence    []DraftEvidence `json:"evidence,omitempty"`
	} `json:"use_cases"`
}

// DraftEvidence is one quoted line supporting a proposed row. Verified is
// set by the server, never the model: it says whether the quote actually
// appears in the transcript it names.
type DraftEvidence struct {
	CallID   string `json:"call_id"`
	CallName string `json:"call_name,omitempty"`
	CallDate string `json:"call_date,omitempty"`
	Quote    string `json:"quote"`
	Verified bool   `json:"verified"`
}

const draftSystem = `You turn customer prose (RFP excerpts, discovery-call notes,
success-criteria emails) into a structured Elastic POC plan. Output STRICT JSON
only -- no markdown fences, no commentary -- matching:

{"sections":[{"name":"...","requirements":[{"capability":"...","description":"...",
"priority":"critical|high|medium|low|unset","key_requirement":false}]}],
"use_cases":[{"name":"...","description":"..."}]}

Rules:
- A requirement's "capability" is one short testable statement of what must be
  proven (a row in a scorecard), not a paragraph. Put nuance in "description".
- Group requirements into 3-8 sections named for capability areas (e.g. "Data
  Ingestion & Integration", "Search & Investigation", "Security Operations").
- "priority" reflects the customer's language: demands and deal-breakers are
  critical/high; mentions and nice-to-haves are medium/low; unstated is unset.
- "key_requirement" is true ONLY where the text clearly implies the item
  decides the overall outcome. Be conservative: most requirements are not key.
- "use_cases" are end-to-end workflows the customer described wanting to see,
  not restatements of single requirements. Omit the array if there are none.
- Never invent requirements the text does not support. Fewer, faithful rows
  beat exhaustive speculation.`

func (a *API) aiDraft(w http.ResponseWriter, r *http.Request) {
	u, _ := userFrom(r.Context())
	if a.ai == nil {
		writeErr(w, http.StatusServiceUnavailable, "the copilot is not configured")
		return
	}
	var req struct {
		Text string `json:"text"`
	}
	if err := decode(r, &req); err != nil || len(strings.TrimSpace(req.Text)) < 40 {
		writeErr(w, http.StatusBadRequest, "paste at least a paragraph of source text")
		return
	}
	if len(req.Text) > 60000 {
		writeErr(w, http.StatusBadRequest, "source text is too long; paste the relevant sections")
		return
	}
	// The engagement must be visible to the caller (route is staff-only).
	if _, err := a.store.GetPOC(r.Context(), u, r.PathValue("id")); err != nil {
		writeStoreErr(w, err, "not found")
		return
	}

	ctx, cancel := context.WithTimeout(r.Context(), 90*time.Second)
	defer cancel()
	raw, err := a.ai.Complete(ctx, draftSystem, req.Text, 16000)
	if err != nil {
		writeErr(w, http.StatusBadGateway, "the copilot did not answer: "+err.Error())
		return
	}
	prop, perr := parseDraft(raw)
	if perr != nil {
		writeErr(w, http.StatusBadGateway, "the copilot returned something unusable; try again")
		return
	}
	a.audit(r.Context(), store.AuditEntry{
		ActorID: u.ID, ActorEmail: u.Email, POCID: r.PathValue("id"), Action: "ai.draft",
		Detail: map[string]any{"chars": len(req.Text), "sections": len(prop.Sections)}, IP: a.clientIP(r),
	})
	writeJSON(w, http.StatusOK, prop)
}

const briefSystem = `You are an Elastic Solutions Architect's analyst. From the
engagement facts given, write a BLUF-style risk brief: 2-4 short paragraphs of
plain prose. Open with the single most important sentence -- the overall state
and the one thing to do next. Then the risks in order of severity: aging
unconfirmed work, stalled demos, blockers and who owes them, unanswered
questions holding work up, key-requirement gaps. Be specific (name
requirements and counts), be honest about bad news,
and never invent facts not present in the data. No headers, no bullet lists,
no preamble about being an AI.`

func (a *API) aiBrief(w http.ResponseWriter, r *http.Request) {
	u, _ := userFrom(r.Context())
	if a.ai == nil {
		writeErr(w, http.StatusServiceUnavailable, "the copilot is not configured")
		return
	}
	pocID := r.PathValue("id")
	facts, err := a.briefFacts(r.Context(), u, pocID)
	if err != nil {
		writeStoreErr(w, err, "could not assemble engagement facts")
		return
	}

	ctx, cancel := context.WithTimeout(r.Context(), 60*time.Second)
	defer cancel()
	brief, err := a.ai.Complete(ctx, briefSystem, facts, 6000)
	if err != nil {
		writeErr(w, http.StatusBadGateway, "the copilot did not answer: "+err.Error())
		return
	}
	a.audit(r.Context(), store.AuditEntry{
		ActorID: u.ID, ActorEmail: u.Email, POCID: pocID, Action: "ai.brief", IP: a.clientIP(r),
	})
	writeJSON(w, http.StatusOK, map[string]string{"brief": strings.TrimSpace(brief)})
}

// briefFacts flattens the engagement's live state into prose the model can
// reason over. Everything here is data the caller can already see; internal
// notes are deliberately excluded so a brief pasted into an email can never
// leak them.
func (a *API) briefFacts(ctx context.Context, u store.User, pocID string) (string, error) {
	poc, err := a.store.GetPOC(ctx, u, pocID)
	if err != nil {
		return "", err
	}
	sc, err := a.store.Scorecard(ctx, u, pocID)
	if err != nil {
		return "", err
	}
	reqs, err := a.store.ListRequirements(ctx, u, pocID)
	if err != nil {
		return "", err
	}
	demos, err := a.store.ListMeetings(ctx, u, pocID)
	if err != nil {
		return "", err
	}
	items, err := a.store.ListActionItems(ctx, u, pocID)
	if err != nil {
		return "", err
	}
	questions, err := a.store.ListQuestions(ctx, u, pocID)
	if err != nil {
		return "", err
	}

	var b strings.Builder
	now := time.Now()
	fmt.Fprintf(&b, "Engagement: %s (status %s). Today: %s.\n", poc.CustomerName, poc.Status, now.Format("2006-01-02"))
	fmt.Fprintf(&b, "Scorecard: %d requirements; %d fit-meets; %d demonstrated; %d confirmed; %d rejected. ",
		sc.Total, sc.FitMeets, sc.Demonstrated, sc.Confirmed, sc.Rejected)
	fmt.Fprintf(&b, "Key requirements: %d total, %d confirmed; verdict %s.\n", sc.UniversalTotal, sc.UniversalConfirmed, sc.Verdict)

	b.WriteString("Requirements (capability | fit | priority | key | demonstrated | confirmation):\n")
	for _, r := range reqs {
		demo := "no"
		if r.DemonstratedOn.Valid {
			demo = r.DemonstratedOn.Time.Format("2006-01-02")
		}
		fmt.Fprintf(&b, "- %q | %s | %s | key=%t | %s | %s\n",
			r.Capability, r.Fit, r.Priority, r.IsUniversal, demo, r.CustomerConfirmation)
	}

	b.WriteString("Demonstrated but awaiting customer confirmation:\n")
	stale := 0
	for _, r := range reqs {
		if r.DemonstratedOn.Valid && r.CustomerConfirmation == "pending" {
			days := int(now.Sub(r.DemonstratedOn.Time).Hours() / 24)
			fmt.Fprintf(&b, "- %q demonstrated %d days ago (priority %s, key=%t)\n", r.Capability, days, r.Priority, r.IsUniversal)
			stale++
		}
	}
	if stale == 0 {
		b.WriteString("- none\n")
	}

	b.WriteString("Meetings (only kind=demo demonstrates requirements):\n")
	for _, d := range demos {
		switch {
		case d.DeliveredOn.Valid:
			fmt.Fprintf(&b, "- %s, held %s: %q covering %d requirements\n", d.Kind, d.DeliveredOn.Time.Format("2006-01-02"), d.Title, len(d.RequirementIDs))
		case d.ScheduledFor.Valid:
			fmt.Fprintf(&b, "- %s, scheduled %s: %q covering %d requirements\n", d.Kind, d.ScheduledFor.Time.Format("2006-01-02"), d.Title, len(d.RequirementIDs))
		default:
			fmt.Fprintf(&b, "- %s, unscheduled: %q\n", d.Kind, d.Title)
		}
	}
	if len(demos) == 0 {
		b.WriteString("- none\n")
	}

	// Unanswered questions are a risk in their own right: work that cannot
	// start until somebody answers is invisible in the scorecard.
	b.WriteString("Unanswered questions:\n")
	unanswered := 0
	for _, q := range questions {
		if q.Status == "answered" {
			continue
		}
		due := "no due date"
		if q.DueOn.Valid {
			due = "due " + q.DueOn.Time.Format("2006-01-02")
			if q.DueOn.Time.Before(now) {
				due = "OVERDUE, was " + due
			}
		}
		fmt.Fprintf(&b, "- [%s, owed by %s side, %s] %s\n", q.Status, q.OwnerSide, due, q.Question)
		unanswered++
	}
	if unanswered == 0 {
		b.WriteString("- none\n")
	}

	b.WriteString("Open action items and blockers:\n")
	open := 0
	for _, it := range items {
		if it.Status == "done" {
			continue
		}
		due := "no due date"
		if it.DueOn.Valid {
			due = "due " + it.DueOn.Time.Format("2006-01-02")
			if it.DueOn.Time.Before(now) {
				due = "OVERDUE, was " + due
			}
		}
		fmt.Fprintf(&b, "- [%s, owed by %s side, %s] %s\n", it.Status, it.OwnerSide, due, it.Title)
		open++
	}
	if open == 0 {
		b.WriteString("- none\n")
	}

	for _, r := range reqs {
		if r.IsUniversal && r.Priority != "critical" && r.Priority != "high" {
			fmt.Fprintf(&b, "Note: key requirement %q has customer priority %q -- unusual.\n", r.Capability, r.Priority)
		}
	}
	return b.String(), nil
}

// stripFences tolerates a model that wraps JSON in markdown fences anyway.
func stripFences(s string) string {
	s = strings.TrimSpace(s)
	if strings.HasPrefix(s, "```") {
		if i := strings.Index(s, "\n"); i >= 0 {
			s = s[i+1:]
		}
		s = strings.TrimSuffix(strings.TrimSpace(s), "```")
	}
	return strings.TrimSpace(s)
}

func parseDraft(raw string) (DraftProposal, error) {
	var prop DraftProposal
	err := json.Unmarshal([]byte(stripFences(raw)), &prop)
	return prop, err
}
