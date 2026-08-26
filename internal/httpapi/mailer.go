package httpapi

import (
	"context"
	"fmt"
	"log/slog"
	"strings"

	"github.com/bandarr-io/poc-toolset/internal/mail"
	"github.com/bandarr-io/poc-toolset/internal/store"
)

// Outbound email. Two rules hold everywhere in this file:
//
//   - Email is never load-bearing. Every send happens after the operation has
//     already succeeded, and a failure is logged, never returned to the user
//     whose action succeeded.
//   - Bodies are BLUF: the ask and the link first, context after. These are
//     operational notes, not newsletters.

// sendAsync delivers in the background so a slow SMTP server never holds a
// request open. The context is deliberately not the request's -- that one is
// cancelled the moment the response is written.
func (a *API) sendAsync(m mail.Message, why string) {
	if a.mail == nil || !a.mail.Enabled() {
		return
	}
	go func() {
		if err := a.mail.Send(context.Background(), m); err != nil {
			slog.Error("email failed", "why", why, "to", m.To, "err", err)
			return
		}
		slog.Info("email sent", "why", why, "to", m.To)
	}()
}

func (a *API) appURL() string {
	if a.cfg.PublicURL != "" {
		return a.cfg.PublicURL
	}
	return "the Touchstone URL your team uses"
}

// inviteEmail tells someone they can create an account, and how.
func (a *API) inviteEmail(to string, role store.Role, invitedBy, engagement string) mail.Message {
	what := "You'll be able to author engagements, run demos, and manage the record."
	switch role {
	case store.RoleCustomer:
		what = "You'll see the scorecard for your evaluation, confirm what has been demonstrated to your team, and comment on any requirement."
	case store.RoleAdmin:
		what = "You'll have admin access: every engagement, plus user management."
	}
	where := ""
	if engagement != "" {
		where = fmt.Sprintf(" for the %s engagement", engagement)
	}
	body := strings.Join([]string{
		fmt.Sprintf("%s invited you to Touchstone%s. Create your account to get in:", invitedBy, where),
		"",
		"  1. Go to " + a.appURL(),
		"  2. Choose \"I was invited — create my account\"",
		"  3. Sign up with this address: " + to,
		"",
		what,
		"",
		"Touchstone is where Elastic runs proof-of-concept evaluations: the requirements being proven, what has been demonstrated, and what the customer has confirmed.",
	}, "\n")
	return mail.Message{To: to, Subject: "You've been invited to Touchstone", Body: body}
}

// resetEmail carries a one-time link. The link is the whole message.
func (a *API) resetEmail(to, url string) mail.Message {
	body := strings.Join([]string{
		"Use this link to set a new Touchstone password. It works once and expires in 24 hours:",
		"",
		"  " + url,
		"",
		"If you didn't ask for this, ignore it — the link is useless without this mailbox, and your current password still works.",
	}, "\n")
	return mail.Message{To: to, Subject: "Reset your Touchstone password", Body: body}
}

// digestEmail is the weekly readout for one recipient.
func (a *API) digestEmail(to, body string) mail.Message {
	return mail.Message{To: to, Subject: "[INFO] - Touchstone weekly digest", Body: body}
}
