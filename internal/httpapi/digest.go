package httpapi

import (
	"context"
	"fmt"
	"log/slog"
	"net/http"
	"strings"
	"time"

	"github.com/bandarr-io/poc-toolset/internal/store"
)

// The weekly digest, rendered server-side so the scheduler and the "send me
// one now" button produce the same text. BLUF: the subject line and first
// paragraph carry the ask; detail follows.

func ownerSides[T any](items []T, side func(T) string) string {
	seen := map[string]bool{}
	var out []string
	for _, it := range items {
		s := side(it)
		if !seen[s] {
			seen[s] = true
			out = append(out, s)
		}
	}
	return strings.Join(out, " and ")
}

func actionSide(it store.ActionItem) string { return it.OwnerSide }
func questionSide(q store.Question) string  { return q.OwnerSide }

// digestFor renders one engagement's digest for a staff reader. The bool is
// false when there is nothing worth sending.
func (a *API) digestFor(ctx context.Context, u store.User, poc store.POC) (subject, body string, worth bool) {
	w, err := a.store.WeeklySyncView(ctx, u, poc.ID)
	if err != nil {
		return "", "", false
	}
	sc, err := a.store.Scorecard(ctx, u, poc.ID)
	if err != nil {
		return "", "", false
	}

	awaiting, blocked, overdue := len(w.AwaitingConfirmation), len(w.BlockedItems), len(w.OverdueItems)
	unanswered := len(w.UnansweredQuestions)
	hasWork := awaiting > 0 || blocked > 0 || overdue > 0 || unanswered > 0
	tag := "INFO"
	if hasWork {
		tag = "ACTION"
	}
	var counts []string
	if awaiting > 0 {
		counts = append(counts, fmt.Sprintf("%d sign-off%s needed", awaiting, plural(awaiting)))
	}
	if blocked > 0 {
		counts = append(counts, fmt.Sprintf("%d blocked", blocked))
	}
	if overdue > 0 {
		counts = append(counts, fmt.Sprintf("%d overdue", overdue))
	}
	if unanswered > 0 {
		counts = append(counts, fmt.Sprintf("%d question%s open", unanswered, plural(unanswered)))
	}
	summary := " — on track"
	if len(counts) > 0 {
		summary = " — " + strings.Join(counts, ", ")
	}
	subject = fmt.Sprintf("[%s] - %s POC sync%s", tag, poc.CustomerName, summary)

	var b strings.Builder
	// BLUF paragraph.
	if awaiting > 0 {
		keys := 0
		for _, r := range w.AwaitingConfirmation {
			if r.IsUniversal {
				keys++
			}
		}
		fmt.Fprintf(&b, "%d demonstrated requirement%s await customer confirmation", awaiting, plural(awaiting))
		if keys > 0 {
			fmt.Fprintf(&b, ", including %d that decide%s the outcome", keys, map[bool]string{true: "", false: "s"}[keys != 1])
		}
		b.WriteString(" — that sign-off is the engagement's progress.\n")
	}
	if blocked > 0 {
		fmt.Fprintf(&b, "%d item%s blocked on the %s side.\n", blocked, plural(blocked), ownerSides(w.BlockedItems, actionSide))
	}
	if overdue > 0 {
		fmt.Fprintf(&b, "%d overdue (%s).\n", overdue, ownerSides(w.OverdueItems, actionSide))
	}
	if unanswered > 0 {
		fmt.Fprintf(&b, "%d question%s still waiting on an answer (%s).\n",
			unanswered, plural(unanswered), ownerSides(w.UnansweredQuestions, questionSide))
	}
	if !hasWork {
		b.WriteString("Nothing outstanding this week.\n")
	}

	fmt.Fprintf(&b, "\nScorecard: %d requirements, %d demonstrated, %d confirmed",
		sc.Total, sc.Demonstrated, sc.Confirmed)
	if sc.UniversalTotal > 0 {
		fmt.Fprintf(&b, ". Key requirements: %d of %d confirmed (%s)",
			sc.UniversalConfirmed, sc.UniversalTotal, sc.Verdict)
	}
	b.WriteString(".\n")
	if poc.TargetCloseOn.Valid {
		days := int(time.Until(poc.TargetCloseOn.Time).Hours() / 24)
		switch {
		case days < 0:
			fmt.Fprintf(&b, "Target close was %s — %d days ago.\n", poc.TargetCloseOn.Time.Format("2 Jan"), -days)
		default:
			fmt.Fprintf(&b, "Target close %s — %d days out.\n", poc.TargetCloseOn.Time.Format("2 Jan"), days)
		}
	}

	section := func(title string, lines []string) {
		if len(lines) == 0 {
			return
		}
		b.WriteString("\n" + title + "\n")
		for _, l := range lines {
			b.WriteString("  - " + l + "\n")
		}
	}
	var awaitLines []string
	for _, r := range w.AwaitingConfirmation {
		s := r.Capability
		if r.IsUniversal {
			s += " [decides outcome]"
		}
		if r.DemonstratedOn.Valid {
			s += ", shown " + r.DemonstratedOn.Time.Format("2 Jan")
		}
		awaitLines = append(awaitLines, s)
	}
	section("Awaiting customer confirmation", awaitLines)

	itemLines := func(items []store.ActionItem) []string {
		var out []string
		for _, it := range items {
			s := fmt.Sprintf("%s (%s side", it.Title, it.OwnerSide)
			if it.OwnerName != "" {
				s += ", " + it.OwnerName
			}
			if it.DueOn.Valid {
				s += ", due " + it.DueOn.Time.Format("2 Jan")
			}
			out = append(out, s+")")
		}
		return out
	}
	section("Blocked", itemLines(w.BlockedItems))
	section("Overdue", itemLines(w.OverdueItems))

	var questionLines []string
	for _, q := range w.UnansweredQuestions {
		s := fmt.Sprintf("%s (%s side to answer", q.Question, q.OwnerSide)
		if q.DueOn.Valid {
			s += ", due " + q.DueOn.Time.Format("2 Jan")
		}
		questionLines = append(questionLines, s+")")
	}
	section("Questions awaiting an answer", questionLines)

	var demoLines []string
	for _, d := range w.Upcoming {
		s := d.Title
		if d.ScheduledFor.Valid {
			s += " — " + d.ScheduledFor.Time.Format("Mon 2 Jan 15:04")
		}
		// WeeklySyncView already reduced each series to its next occurrence;
		// saying so stops the line reading like a one-off.
		if d.SeriesID.Valid {
			s += " (next in the series)"
		}
		if n := len(d.RequirementIDs); n > 0 {
			s += fmt.Sprintf(", covers %d requirement%s", n, plural(n))
		}
		demoLines = append(demoLines, s)
	}
	section("Coming up", demoLines)

	fmt.Fprintf(&b, "\n%s/#/pocs/%s/sync\n", a.appURL(), poc.ID)
	b.WriteString("\nTo stop these, turn off the weekly digest on any engagement's Sync tab.\n")
	return subject, b.String(), true
}

func plural(n int) string {
	if n == 1 {
		return ""
	}
	return "s"
}

// sendDigestNow emails the caller their own digest for one engagement -- the
// "send me one now" button, and the way to check the scheduled mail will look
// right before Monday.
func (a *API) sendDigestNow(w http.ResponseWriter, r *http.Request) {
	u, _ := userFrom(r.Context())
	if a.mail == nil || !a.mail.Enabled() {
		writeErr(w, http.StatusServiceUnavailable, "email is not configured on this server")
		return
	}
	poc, err := a.store.GetPOC(r.Context(), u, r.PathValue("id"))
	if err != nil {
		writeStoreErr(w, err, "not found")
		return
	}
	subject, body, _ := a.digestFor(r.Context(), u, poc)
	a.sendAsync(a.digestEmail(u.Email, body), "digest test")
	_ = subject
	a.audit(r.Context(), store.AuditEntry{
		ActorID: u.ID, ActorEmail: u.Email, POCID: poc.ID, Action: "digest.send_test",
		IP: a.clientIP(r),
	})
	writeJSON(w, http.StatusOK, map[string]string{"sent_to": u.Email})
}

// SendWeeklyDigests mails every Elastic member of every active engagement
// their own digest. Customers are never included: this is an internal
// operational note, and it names internal owners.
func (a *API) SendWeeklyDigests(ctx context.Context) {
	if a.mail == nil || !a.mail.Enabled() {
		return
	}
	staff, err := a.store.AllStaffForDigest(ctx)
	if err != nil {
		slog.Error("weekly digest: could not list staff", "err", err)
		return
	}
	sent := 0
	for _, u := range staff {
		// Demo and reserved-TLD accounts exist so the app can be shown; mail to
		// them hard-bounces, and bounces are charged against the sending
		// domain's reputation -- which here is shared with the rest of Elastic.
		if !deliverable(u.Email) {
			slog.Info("weekly digest skipped (undeliverable domain)", "to", u.Email)
			continue
		}
		pocs, err := a.store.ListPOCs(ctx, u)
		if err != nil {
			continue
		}
		var parts []string
		for _, p := range pocs {
			if p.Status != "active" {
				continue
			}
			subject, body, worth := a.digestFor(ctx, u, p)
			if !worth {
				continue
			}
			parts = append(parts, subject+"\n\n"+body)
		}
		if len(parts) == 0 {
			continue
		}
		body := strings.Join(parts, "\n"+strings.Repeat("-", 60)+"\n\n")
		if err := a.mail.Send(ctx, a.digestEmail(u.Email, body)); err != nil {
			slog.Error("weekly digest failed", "to", u.Email, "err", err)
			continue
		}
		sent++
	}
	slog.Info("weekly digest sent", "recipients", sent)
}

// deliverable reports whether an address is worth attempting. RFC 2606 reserves
// .test, .example, .invalid, and .localhost for exactly this purpose; .demo is
// this app's own convention for seeded demo accounts.
func deliverable(email string) bool {
	at := strings.LastIndex(email, "@")
	if at < 0 {
		return false
	}
	domain := strings.ToLower(email[at+1:])
	for _, bad := range []string{".test", ".example", ".invalid", ".localhost", ".demo"} {
		if strings.HasSuffix(domain, bad) {
			return false
		}
	}
	switch domain {
	case "example.com", "example.net", "example.org":
		return false
	}
	return true
}

// Deliverable exposes the bounce guard to tests.
func Deliverable(email string) bool { return deliverable(email) }

// setDigestPref lets a person silence their own weekly mail.
func (a *API) setDigestPref(w http.ResponseWriter, r *http.Request) {
	u, _ := userFrom(r.Context())
	var req struct {
		OptOut bool `json:"opt_out"`
	}
	if err := decode(r, &req); err != nil {
		writeErr(w, http.StatusBadRequest, errBadInput.Error())
		return
	}
	if err := a.store.SetDigestOptOut(r.Context(), u, req.OptOut); err != nil {
		writeStoreErr(w, err, "could not save the preference")
		return
	}
	a.audit(r.Context(), store.AuditEntry{
		ActorID: u.ID, ActorEmail: u.Email, Action: "user.digest_pref",
		EntityType: "user", EntityID: u.ID,
		Detail: map[string]any{"opt_out": req.OptOut}, IP: a.clientIP(r),
	})
	writeJSON(w, http.StatusOK, map[string]bool{"opt_out": req.OptOut})
}
