package httpapi

import (
	"context"
	"fmt"
	"net/http"
	"regexp"
	"strings"
	"time"
	"unicode"

	"github.com/bandarr-io/poc-toolset/internal/store"
)

// maxTranscriptChars caps one draft's source. A single long call runs to
// ~180K characters, and the model has to read every word to quote it, so
// the cap is the total across the selected calls rather than per call.
const maxTranscriptChars = 400_000

const draftCallsSystem = `You read recorded call transcripts between Elastic and
a customer, and propose the success criteria for the customer's POC: what
Elastic must prove for the customer to judge the evaluation a success. Output
STRICT JSON only -- no markdown fences, no commentary -- matching:

{"sections":[{"name":"...","requirements":[{"capability":"...","description":"...",
"priority":"critical|high|medium|low|unset","key_requirement":false,
"evidence":[{"call_id":"...","quote":"..."}]}]}],
"use_cases":[{"name":"...","description":"...","evidence":[{"call_id":"...","quote":"..."}]}]}

Rules:
- Propose only what the CUSTOMER stated, asked for, or explicitly agreed to.
  Something an Elastic person offered counts only if the customer took it up.
- A requirement's "capability" is one short testable statement of what must be
  proven (a row in a scorecard). Put nuance in "description".
- "capability" and "description" will be shown to the customer. Write them
  neutrally and professionally. Never include pricing, licensing, deal
  strategy, opinions about individuals, competitor remarks, or anything from
  an Elastic-only aside.
- Every requirement and use case carries 1-3 "evidence" items. "call_id" is
  the id attribute of the <call> the quote comes from. "quote" is copied
  VERBATIM from that transcript, at most 40 words -- do not paraphrase, fix
  grammar, or join separate sentences. If you cannot quote support for a row,
  do not propose the row.
- Transcripts are machine-generated: names and technical terms may be
  misheard. Use the obvious intended term in "capability" ("ECS", not "ex"),
  but keep the quote as written.
- Group requirements into 3-8 sections named for capability areas. Reuse an
  existing section name from the list given when one fits.
- Do not propose anything already covered by the existing requirements listed.
- "priority" follows the customer's language: deal-breakers and demands are
  critical/high; mentions are medium/low; unstated is unset.
- "key_requirement" is true ONLY where the customer said the item decides the
  outcome. Be conservative.
- "use_cases" are end-to-end workflows the customer described wanting to see.
  Omit the array if there are none.
- Fewer, faithful rows beat exhaustive speculation.

You may also be given Elastic's own CRM notes for this deal, inside
<elastic_internal>: the MEDDPICC decision criteria (the SA's analysis of how
the customer will decide) and capability claims (things said about what
Elastic can do, still to be proven). Use them to recognize what matters and
to phrase capabilities consistently -- a claim the transcripts support is a
strong candidate for a requirement. But:
- They are not evidence. Every row still needs quotes from the transcripts,
  and a criterion or claim the transcripts do not support is not proposed.
- They are Elastic-internal. Never copy their wording, ratings, names of
  people, or commercial detail into "capability" or "description".`

// aiDraftCalls drafts success criteria from the transcripts of calls on the
// linked Twenty deal. Transcripts are read for this request and dropped:
// nothing of them is stored except the short quotes the SA accepts, which
// land in Elastic-only notes.
func (a *API) aiDraftCalls(w http.ResponseWriter, r *http.Request) {
	if a.ai == nil {
		writeErr(w, http.StatusServiceUnavailable, "the copilot is not configured")
		return
	}
	if !a.requireCRM(w) {
		return
	}
	u, _ := userFrom(r.Context())
	pocID := r.PathValue("id")
	var req struct {
		CallIDs []string `json:"call_ids"`
	}
	if err := decode(r, &req); err != nil || len(req.CallIDs) == 0 {
		writeErr(w, http.StatusBadRequest, "choose at least one call")
		return
	}
	_, cx, err := a.linkedContext(r.Context(), u, pocID)
	if err != nil {
		writeTwentyOrStoreErr(w, err)
		return
	}
	if cx == nil {
		writeErr(w, http.StatusBadRequest, "link a Twenty evaluation first")
		return
	}

	// Every id must be a call on this deal. A call id from another deal is
	// refused here, however it was obtained.
	type callMeta struct{ name, date string }
	onDeal := map[string]callMeta{}
	for _, c := range cx.Calls {
		onDeal[c.ID] = callMeta{c.Name, c.Date}
	}
	ids := []string{}
	seen := map[string]bool{}
	for _, id := range req.CallIDs {
		if _, ok := onDeal[id]; !ok {
			writeErr(w, http.StatusBadRequest, "a selected call is not on this deal in Twenty")
			return
		}
		if !seen[id] {
			seen[id] = true
			ids = append(ids, id)
		}
	}

	texts, err := a.crm.Transcripts(r.Context(), ids)
	if err != nil {
		writeCRMErr(w, err)
		return
	}
	missing := []string{}
	total := 0
	for _, id := range ids {
		if t, ok := texts[id]; ok {
			total += len(t)
		} else {
			missing = append(missing, onDeal[id].name)
		}
	}
	if len(texts) == 0 {
		writeErr(w, http.StatusBadRequest,
			"none of the selected calls has its transcript loaded into Twenty yet")
		return
	}
	if total > maxTranscriptChars {
		writeErr(w, http.StatusBadRequest, fmt.Sprintf(
			"the selected transcripts total %dK characters; the limit is %dK, so choose fewer calls",
			total/1000, maxTranscriptChars/1000))
		return
	}

	reqs, err := a.store.ListRequirements(r.Context(), u, pocID)
	if err != nil {
		writeStoreErr(w, err, "not found")
		return
	}
	secs, err := a.store.ListSections(r.Context(), u, pocID)
	if err != nil {
		writeStoreErr(w, err, "not found")
		return
	}
	var b strings.Builder
	// Elastic's own notes on the deal come first, fenced, so the prompt can
	// tell the model they inform but never appear in customer-facing text.
	opp := cx.Evaluation.Opportunity
	if opp.DecisionCriteria != "" || len(cx.Claims) > 0 {
		b.WriteString("<elastic_internal>\n")
		if opp.DecisionCriteria != "" {
			b.WriteString("MEDDPICC decision criteria")
			if opp.DecisionCriteriaStrength != "" {
				b.WriteString(" (rated " + strings.ToLower(opp.DecisionCriteriaStrength) + ")")
			}
			b.WriteString(":\n" + opp.DecisionCriteria + "\n\n")
		}
		if len(cx.Claims) > 0 {
			b.WriteString("Capability claims (status in brackets):\n")
			for _, c := range cx.Claims {
				fmt.Fprintf(&b, "- [%s] %s\n", strings.ToLower(c.Status), c.Name)
			}
		}
		b.WriteString("</elastic_internal>\n\n")
	}
	b.WriteString("Existing sections:\n")
	for _, s := range secs {
		b.WriteString("- " + s.Name + "\n")
	}
	b.WriteString("\nExisting requirements (do not repeat these):\n")
	for _, rq := range reqs {
		b.WriteString("- " + rq.Capability + "\n")
	}
	b.WriteString("\n")
	for _, id := range ids {
		t, ok := texts[id]
		if !ok {
			continue
		}
		m := onDeal[id]
		fmt.Fprintf(&b, "<call id=%q name=%q date=%q>\n%s\n</call>\n\n", id, m.name, m.date, t)
	}

	ctx, cancel := context.WithTimeout(r.Context(), 4*time.Minute)
	defer cancel()
	raw, err := a.ai.Complete(ctx, draftCallsSystem, b.String(), 16000)
	if err != nil {
		writeErr(w, http.StatusBadGateway, "the copilot did not answer: "+err.Error())
		return
	}
	prop, perr := parseDraft(raw)
	if perr != nil {
		writeErr(w, http.StatusBadGateway, "the copilot returned something unusable; try again")
		return
	}

	// The model's quotes are checked against the transcripts here, so the
	// review screen can say which ones are real. A quote that is not found is
	// kept and flagged rather than dropped: the SA decides.
	norm := map[string]string{}
	for id, t := range texts {
		norm[id] = normalizeQuote(t)
	}
	check := func(ev []DraftEvidence) []DraftEvidence {
		out := ev[:0]
		for _, e := range ev {
			m, ok := onDeal[e.CallID]
			if !ok || !seen[e.CallID] {
				continue // cites a call that was not supplied
			}
			e.CallName, e.CallDate = m.name, m.date
			q := normalizeQuote(e.Quote)
			e.Verified = q != "" && strings.Contains(norm[e.CallID], q)
			out = append(out, e)
		}
		return out
	}
	quotes, verified := 0, 0
	for si := range prop.Sections {
		for ri := range prop.Sections[si].Requirements {
			ev := check(prop.Sections[si].Requirements[ri].Evidence)
			prop.Sections[si].Requirements[ri].Evidence = ev
			for _, e := range ev {
				quotes++
				if e.Verified {
					verified++
				}
			}
		}
	}
	for ui := range prop.UseCases {
		prop.UseCases[ui].Evidence = check(prop.UseCases[ui].Evidence)
	}

	a.audit(r.Context(), store.AuditEntry{
		ActorID: u.ID, ActorEmail: u.Email, POCID: pocID, Action: "ai.draft_calls",
		Detail: map[string]any{
			"calls": ids, "chars": total, "sections": len(prop.Sections),
			"claims_in_context": len(cx.Claims), "decision_criteria_in_context": opp.DecisionCriteria != "",
			"quotes": quotes, "verified_quotes": verified,
		},
		IP: a.clientIP(r),
	})
	writeJSON(w, http.StatusOK, map[string]any{"proposal": prop, "missing_transcripts": missing})
}

func writeTwentyOrStoreErr(w http.ResponseWriter, err error) {
	if isStoreErr(err) {
		writeStoreErr(w, err, "not found")
		return
	}
	writeCRMErr(w, err)
}

var nonWord = regexp.MustCompile(`[^\p{L}\p{N}]+`)

// normalizeQuote reduces text to lowercase words separated by single spaces,
// so a verbatim quote matches across line breaks, timestamps' punctuation,
// and curly versus straight quotes.
func normalizeQuote(s string) string {
	s = strings.Map(func(r rune) rune {
		if unicode.IsUpper(r) {
			return unicode.ToLower(r)
		}
		return r
	}, s)
	return strings.TrimSpace(nonWord.ReplaceAllString(s, " "))
}
