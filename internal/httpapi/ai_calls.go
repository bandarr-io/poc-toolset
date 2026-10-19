package httpapi

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"regexp"
	"sort"
	"strings"
	"sync"
	"time"
	"unicode"

	"github.com/bandarr-io/poc-toolset/internal/ai"
	"github.com/bandarr-io/poc-toolset/internal/store"
	"github.com/bandarr-io/poc-toolset/internal/twenty"
)

// A transcript draft reads every selected call, however many. The model can
// only read so much at once, so the calls are packed into batches of at most
// draftBatchChars, each batch is drafted on its own (a few at a time), and a
// final pass merges the batches' proposals into one. maxDraftChars bounds a
// single run (the largest deal today is ~1.3M characters).
const maxDraftChars = 2_500_000

// draftBatchChars is a variable so tests can force several batches.
var draftBatchChars = 350_000

const draftConcurrency = 3

// draftMaxTokens is the output budget for one batch or the merge. The model
// thinks before it answers and the thinking counts against this, so it is
// set well above the size of the JSON itself (Sonnet 5 allows 128K).
const draftMaxTokens = 64000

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

const consolidateSystem = `You merge several partial drafts of one customer's POC
success criteria into a single draft. Each partial draft was written from a
different batch of call transcripts with the same customer, so the same
criterion often appears more than once in different words. Output STRICT JSON
only -- no markdown fences, no commentary -- in the same shape as the drafts:

{"sections":[{"name":"...","requirements":[{"capability":"...","description":"...",
"priority":"critical|high|medium|low|unset","key_requirement":false,
"evidence":[{"call_id":"...","quote":"..."}]}]}],
"use_cases":[{"name":"...","description":"...","evidence":[{"call_id":"...","quote":"..."}]}]}

Rules:
- Merge rows that ask for the same thing to be proven into one row. Keep the
  clearest, most specific capability wording; combine descriptions only where
  that adds detail.
- A merged row's evidence is the union of its sources' evidence, at most 3
  items, preferring quotes from different calls. Copy each evidence item
  EXACTLY as given. Never edit a quote or a call_id, and never write a new one.
- Never add a row that is in no partial draft. Drop a row only when it
  duplicates another row or one of the existing requirements listed.
- "priority" is the highest among the merged rows. "key_requirement" is true
  if any merged row had it true.
- Group requirements into 3-8 sections named for capability areas, reusing an
  existing section name where one fits.
- Merge use cases the same way.
- "capability" and "description" are shown to the customer: keep them neutral
  and professional.`

// draftJob is one transcript draft running in the background. A run can take
// several minutes, longer than a request should be held open through the
// proxy, so the POST starts it and the panel polls. Jobs live in memory: a
// restart loses a running one and the SA starts it again. Nothing in a job is
// a record -- the proposal becomes rows only when the SA accepts it.
type draftJob struct {
	mu           sync.Mutex
	id           string
	pocID        string
	userID       string
	status       string // running | done | failed
	stage        string
	batchesDone  int
	batchesTotal int
	proposal     *DraftProposal
	missing      []string
	notice       string
	err          string
	finished     time.Time
}

func (j *draftJob) set(f func(j *draftJob)) {
	j.mu.Lock()
	defer j.mu.Unlock()
	f(j)
}

func (j *draftJob) view() map[string]any {
	j.mu.Lock()
	defer j.mu.Unlock()
	out := map[string]any{
		"job_id": j.id, "status": j.status, "stage": j.stage,
		"batches_done": j.batchesDone, "batches_total": j.batchesTotal,
		"missing_transcripts": j.missing,
	}
	if j.proposal != nil {
		out["proposal"] = j.proposal
	}
	if j.notice != "" {
		out["notice"] = j.notice
	}
	if j.err != "" {
		out["error"] = j.err
	}
	return out
}

type draftJobs struct {
	mu sync.Mutex
	m  map[string]*draftJob
}

func newDraftJobs() *draftJobs { return &draftJobs{m: map[string]*draftJob{}} }

func (d *draftJobs) add(j *draftJob) {
	d.mu.Lock()
	defer d.mu.Unlock()
	d.m[j.id] = j
}

func (d *draftJobs) get(id string) *draftJob {
	d.mu.Lock()
	defer d.mu.Unlock()
	return d.m[id]
}

// sweep drops jobs finished more than an hour ago.
func (d *draftJobs) sweep() {
	d.mu.Lock()
	defer d.mu.Unlock()
	for id, j := range d.m {
		j.mu.Lock()
		old := j.status != "running" && time.Since(j.finished) > time.Hour
		j.mu.Unlock()
		if old {
			delete(d.m, id)
		}
	}
}

type draftCall struct {
	id, name, date string
	text           string
}

// planBatches packs calls, oldest first, into batches of at most
// draftBatchChars. A call larger than that travels alone rather than being
// cut: a quote from half a transcript cannot be checked against the rest.
func planBatches(calls []draftCall) [][]draftCall {
	sort.SliceStable(calls, func(i, k int) bool { return calls[i].date < calls[k].date })
	var out [][]draftCall
	var cur []draftCall
	size := 0
	for _, c := range calls {
		if len(cur) > 0 && size+len(c.text) > draftBatchChars {
			out = append(out, cur)
			cur, size = nil, 0
		}
		cur = append(cur, c)
		size += len(c.text)
	}
	if len(cur) > 0 {
		out = append(out, cur)
	}
	return out
}

// aiDraftCalls starts a draft of success criteria from the transcripts of
// calls on the linked Twenty deal. Everything that can be refused is checked
// here, before the job starts; the job itself only talks to the model.
// Transcripts are read for the run and dropped: nothing of them is stored
// except the short quotes the SA accepts, which land in Elastic-only notes.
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
		slog.Warn("transcript draft refused", "poc", pocID, "user", u.Email, "err", err)
		writeTwentyOrStoreErr(w, err)
		return
	}
	// From here the caller can see the engagement, so a refusal is recorded
	// on it: a draft that never started otherwise leaves no trace at all.
	refuse := func(status int, reason string) {
		slog.Warn("transcript draft refused", "poc", pocID, "user", u.Email, "reason", reason)
		a.audit(r.Context(), store.AuditEntry{ActorID: u.ID, ActorEmail: u.Email, POCID: pocID,
			Action: "ai.draft_calls.refused", Detail: map[string]any{"reason": reason, "calls": len(req.CallIDs)},
			IP: a.clientIP(r)})
		writeErr(w, status, reason)
	}
	if cx == nil {
		refuse(http.StatusBadRequest, "link a Twenty evaluation first")
		return
	}

	// Every id must be a call on this deal. A call id from another deal is
	// refused here, however it was obtained.
	onDeal := map[string]twenty.Call{}
	for _, c := range cx.Calls {
		onDeal[c.ID] = c
	}
	ids := []string{}
	seen := map[string]bool{}
	for _, id := range req.CallIDs {
		if _, ok := onDeal[id]; !ok {
			refuse(http.StatusBadRequest, "a selected call is not on this deal in Twenty")
			return
		}
		if !seen[id] {
			seen[id] = true
			ids = append(ids, id)
		}
	}

	texts, err := a.crm.Transcripts(r.Context(), ids)
	if err != nil {
		refuse(http.StatusBadGateway, "Twenty did not answer: "+err.Error())
		return
	}
	missing := []string{}
	calls := []draftCall{}
	total := 0
	for _, id := range ids {
		c := onDeal[id]
		if t, ok := texts[id]; ok {
			total += len(t)
			calls = append(calls, draftCall{id: id, name: c.Name, date: c.Date, text: t})
		} else {
			missing = append(missing, c.Name)
		}
	}
	if len(calls) == 0 {
		refuse(http.StatusBadRequest, "none of the selected calls has its transcript loaded into Twenty yet")
		return
	}
	if total > maxDraftChars {
		refuse(http.StatusBadRequest, fmt.Sprintf(
			"the selected transcripts total %dK characters; one draft reads at most %dK",
			total/1000, maxDraftChars/1000))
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
	var existing strings.Builder
	existing.WriteString("Existing sections:\n")
	for _, s := range secs {
		existing.WriteString("- " + s.Name + "\n")
	}
	existing.WriteString("\nExisting requirements (do not repeat these):\n")
	for _, rq := range reqs {
		existing.WriteString("- " + rq.Capability + "\n")
	}

	// Elastic's own notes on the deal come first, fenced, so the prompt can
	// tell the model they inform but never appear in customer-facing text.
	var header strings.Builder
	opp := cx.Evaluation.Opportunity
	if opp.DecisionCriteria != "" || len(cx.Claims) > 0 {
		header.WriteString("<elastic_internal>\n")
		if opp.DecisionCriteria != "" {
			header.WriteString("MEDDPICC decision criteria")
			if opp.DecisionCriteriaStrength != "" {
				header.WriteString(" (rated " + strings.ToLower(opp.DecisionCriteriaStrength) + ")")
			}
			header.WriteString(":\n" + opp.DecisionCriteria + "\n\n")
		}
		if len(cx.Claims) > 0 {
			header.WriteString("Capability claims (status in brackets):\n")
			for _, c := range cx.Claims {
				fmt.Fprintf(&header, "- [%s] %s\n", strings.ToLower(c.Status), c.Name)
			}
		}
		header.WriteString("</elastic_internal>\n\n")
	}
	header.WriteString(existing.String())
	header.WriteString("\n")

	batches := planBatches(calls)
	idBytes := make([]byte, 12)
	_, _ = rand.Read(idBytes)
	job := &draftJob{
		id: hex.EncodeToString(idBytes), pocID: pocID, userID: u.ID,
		status: "running", stage: "Reading transcripts",
		batchesTotal: len(batches), missing: missing,
	}
	a.jobs.add(job)

	auditBase := map[string]any{
		"calls": ids, "chars": total, "batches": len(batches),
		"claims_in_context": len(cx.Claims), "decision_criteria_in_context": opp.DecisionCriteria != "",
	}
	a.audit(r.Context(), store.AuditEntry{ActorID: u.ID, ActorEmail: u.Email, POCID: pocID,
		Action: "ai.draft_calls.start", Detail: map[string]any{"job": job.id, "calls": len(ids),
			"chars": total, "batches": len(batches)}, IP: a.clientIP(r)})
	slog.Info("transcript draft started", "job", job.id, "poc", pocID, "calls", len(ids), "batches", len(batches))
	a.jobsWG.Add(1)
	go a.runDraftJob(job, u, calls, batches, header.String(), existing.String(), auditBase, a.clientIP(r))

	writeJSON(w, http.StatusAccepted, job.view())
}

// aiDraftCallsJob reports a running draft. Only the person who started it, on
// the engagement it was started for, can read it.
func (a *API) aiDraftCallsJob(w http.ResponseWriter, r *http.Request) {
	u, _ := userFrom(r.Context())
	j := a.jobs.get(r.PathValue("job"))
	if j == nil || j.pocID != r.PathValue("id") || j.userID != u.ID {
		writeErr(w, http.StatusNotFound, "not found")
		return
	}
	writeJSON(w, http.StatusOK, j.view())
}

func (a *API) runDraftJob(job *draftJob, u store.User, calls []draftCall, batches [][]draftCall,
	header, existing string, auditDetail map[string]any, ip string) {
	defer a.jobsWG.Done()
	// Derived from the API's job context, so a shutdown cancels the run and
	// it is recorded as interrupted instead of vanishing.
	ctx, cancel := context.WithTimeout(a.jobsCtx, 20*time.Minute)
	defer cancel()
	auditJob := func() {
		// A fresh context: the job's own may already be cancelled, and the
		// record of how it ended must still be written.
		actx, acancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer acancel()
		auditDetail["job"] = job.id
		a.audit(actx, store.AuditEntry{ActorID: u.ID, ActorEmail: u.Email, POCID: job.pocID,
			Action: "ai.draft_calls", Detail: auditDetail, IP: ip})
	}

	fail := func(msg string) {
		if a.jobsCtx.Err() != nil {
			msg = "interrupted because the server restarted (a deploy or reboot); start the draft again"
		}
		job.set(func(j *draftJob) { j.status, j.err, j.finished = "failed", msg, time.Now() })
		auditDetail["error"] = msg
		slog.Warn("transcript draft failed", "job", job.id, "poc", job.pocID, "err", msg)
		auditJob()
	}

	// One model call per batch, a few at a time. A batch that runs out of
	// output room is split in half and each half drafted on its own, down to
	// a single call; any other failure is retried once. Every result goes on
	// to the merge, so a split costs time, not completeness.
	var (
		mu      sync.Mutex
		results []DraftProposal
		failure error
	)
	sem := make(chan struct{}, draftConcurrency)
	var wg sync.WaitGroup
	var draftBatch func(label string, batch []draftCall)
	draftBatch = func(label string, batch []draftCall) {
		defer wg.Done()
		sem <- struct{}{}
		var b strings.Builder
		b.WriteString(header)
		if len(batches) > 1 || label != "1" {
			b.WriteString("This is one batch of the calls; the other batches are drafted separately and merged.\n\n")
		}
		for _, c := range batch {
			fmt.Fprintf(&b, "<call id=%q name=%q date=%q>\n%s\n</call>\n\n", c.id, c.name, c.date, c.text)
		}
		var prop DraftProposal
		var err error
		for attempt := 0; attempt < 2; attempt++ {
			var raw string
			raw, err = a.ai.Complete(ctx, draftCallsSystem, b.String(), draftMaxTokens)
			if err == nil {
				if prop, err = parseDraft(raw); err == nil {
					break
				}
			}
			slog.Warn("transcript draft batch", "batch", label, "calls", len(batch), "attempt", attempt+1, "err", err)
			if errors.Is(err, ai.ErrMaxTokens) || errors.Is(err, ai.ErrRefused) {
				break // the same request would end the same way
			}
		}
		<-sem

		if errors.Is(err, ai.ErrMaxTokens) && len(batch) > 1 {
			half := len(batch) / 2
			job.set(func(j *draftJob) { j.batchesTotal++ }) // one batch became two
			wg.Add(2)
			go draftBatch(label+"a", batch[:half])
			go draftBatch(label+"b", batch[half:])
			return
		}
		mu.Lock()
		if err != nil {
			if failure == nil {
				failure = fmt.Errorf("batch %s (%d calls): %w", label, len(batch), err)
			}
		} else {
			results = append(results, prop)
		}
		mu.Unlock()
		job.set(func(j *draftJob) {
			j.batchesDone++
			j.stage = fmt.Sprintf("Read %d of %d batches", j.batchesDone, j.batchesTotal)
		})
	}
	for i, batch := range batches {
		wg.Add(1)
		go draftBatch(fmt.Sprint(i+1), batch)
	}
	wg.Wait()
	if failure != nil {
		fail("the copilot could not draft " + failure.Error())
		return
	}

	prop := results[0]
	if len(results) > 1 {
		job.set(func(j *draftJob) { j.stage = "Merging the batches into one draft" })
		merged, err := a.consolidate(ctx, existing, results)
		if err != nil {
			// The batches are still good; show them merged by section name
			// rather than lose the run, and say so.
			slog.Warn("transcript draft consolidation", "err", err)
			merged = mergeBySection(results)
			job.set(func(j *draftJob) {
				j.notice = "The batches could not be merged automatically, so similar rows from different calls may repeat. Untick the duplicates."
			})
		}
		prop = merged
	}

	// The model's quotes are checked against the transcripts here, so the
	// review screen can say which ones are real. A quote that is not found is
	// kept and flagged rather than dropped: the SA decides.
	byID := map[string]draftCall{}
	norm := map[string]string{}
	for _, c := range calls {
		byID[c.id] = c
		norm[c.id] = normalizeQuote(c.text)
	}
	quotes, verified := 0, 0
	check := func(ev []DraftEvidence) []DraftEvidence {
		out := ev[:0]
		for _, e := range ev {
			c, ok := byID[e.CallID]
			if !ok {
				continue // cites a call that was not supplied
			}
			e.CallName, e.CallDate = c.name, c.date
			q := normalizeQuote(e.Quote)
			e.Verified = q != "" && strings.Contains(norm[e.CallID], q)
			quotes++
			if e.Verified {
				verified++
			}
			out = append(out, e)
		}
		return out
	}
	for si := range prop.Sections {
		for ri := range prop.Sections[si].Requirements {
			prop.Sections[si].Requirements[ri].Evidence = check(prop.Sections[si].Requirements[ri].Evidence)
		}
	}
	for ui := range prop.UseCases {
		prop.UseCases[ui].Evidence = check(prop.UseCases[ui].Evidence)
	}

	job.set(func(j *draftJob) {
		j.status, j.stage, j.proposal, j.finished = "done", "Done", &prop, time.Now()
	})
	auditDetail["sections"], auditDetail["quotes"], auditDetail["verified_quotes"] = len(prop.Sections), quotes, verified
	slog.Info("transcript draft finished", "job", job.id, "poc", job.pocID, "quotes", quotes, "verified", verified)
	auditJob()
}

// consolidate asks the model to merge the batches' proposals into one,
// retrying once. Its input is the proposals alone, not the transcripts.
func (a *API) consolidate(ctx context.Context, existing string, parts []DraftProposal) (DraftProposal, error) {
	var b strings.Builder
	b.WriteString(existing)
	b.WriteString("\n")
	for i, p := range parts {
		js, err := json.Marshal(p)
		if err != nil {
			return DraftProposal{}, err
		}
		fmt.Fprintf(&b, "<draft batch=\"%d\">\n%s\n</draft>\n\n", i+1, js)
	}
	var err error
	for attempt := 0; attempt < 2; attempt++ {
		var raw string
		raw, err = a.ai.Complete(ctx, consolidateSystem, b.String(), draftMaxTokens)
		if err == nil {
			var prop DraftProposal
			if prop, err = parseDraft(raw); err == nil {
				return prop, nil
			}
		}
	}
	return DraftProposal{}, err
}

// mergeBySection is the fallback when consolidation fails: the batches'
// sections joined by name, with exact duplicate capabilities dropped.
func mergeBySection(parts []DraftProposal) DraftProposal {
	var out DraftProposal
	idx := map[string]int{}
	seenCap := map[string]bool{}
	seenUC := map[string]bool{}
	for _, p := range parts {
		for _, s := range p.Sections {
			key := strings.ToLower(strings.TrimSpace(s.Name))
			i, ok := idx[key]
			if !ok {
				i = len(out.Sections)
				idx[key] = i
				s2 := s
				s2.Requirements = nil
				out.Sections = append(out.Sections, s2)
			}
			for _, rq := range s.Requirements {
				c := strings.ToLower(strings.TrimSpace(rq.Capability))
				if seenCap[c] {
					continue
				}
				seenCap[c] = true
				out.Sections[i].Requirements = append(out.Sections[i].Requirements, rq)
			}
		}
		for _, uc := range p.UseCases {
			n := strings.ToLower(strings.TrimSpace(uc.Name))
			if !seenUC[n] {
				seenUC[n] = true
				out.UseCases = append(out.UseCases, uc)
			}
		}
	}
	return out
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
