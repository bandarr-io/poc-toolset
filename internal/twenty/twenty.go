// Package twenty reads the SA's Twenty CRM and writes exactly two fields back.
//
// Twenty is where deal context already lives: the opportunity, the people and
// their roles, every call with its transcript, the capability claims made in
// meetings, and the product gaps the customer raised. An engagement links to
// one technicalEvaluation -- Twenty's record of a POC -- and everything else
// is reached through that evaluation's opportunity, so an engagement can never
// pull another deal's data.
//
// The only write is RecordOutcome, which stamps the evaluation's outcome and
// actual end date when the engagement closes. Everything else in Twenty is
// owned by the SA's own tooling (~/crm), which is why the write surface is one
// function and not a general client.
package twenty

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"regexp"
	"strings"
	"time"
)

// CRM is what the API needs from Twenty. An interface so handler tests can
// substitute a fake; nil on the API means the integration is not configured.
type CRM interface {
	SearchEvaluations(ctx context.Context, q string) ([]EvaluationSummary, error)
	Evaluation(ctx context.Context, id string) (Evaluation, error)
	Context(ctx context.Context, evaluationID string) (Context, error)
	Transcripts(ctx context.Context, callIDs []string) (map[string]string, error)
	TranscriptSizes(ctx context.Context, callIDs []string) (map[string]int, error)
	RecordOutcome(ctx context.Context, evaluationID string, w Writeback) error
}

// EvaluationSummary is one search hit.
type EvaluationSummary struct {
	ID              string `json:"id"`
	Name            string `json:"name"`
	EvaluationType  string `json:"evaluation_type"`
	OpportunityName string `json:"opportunity_name"`
}

type Evaluation struct {
	ID                   string      `json:"id"`
	Name                 string      `json:"name"`
	EvaluationType       string      `json:"evaluation_type"`
	PlannedEndDate       string      `json:"planned_end_date"`
	ActualEndDate        string      `json:"actual_end_date"`
	Outcome              string      `json:"outcome"`
	CriteriaDocumentedAt string      `json:"criteria_documented_at"`
	CriteriaConfirmedAt  string      `json:"criteria_confirmed_at"`
	Opportunity          Opportunity `json:"opportunity"`
}

type Opportunity struct {
	ID               string `json:"id"`
	Name             string `json:"name"`
	Stage            string `json:"stage"`
	CloseDate        string `json:"close_date"`
	AmountMicros     int64  `json:"amount_micros"`
	Currency         string `json:"currency"`
	AEOwner          string `json:"ae_owner"`
	PrimarySA        string `json:"primary_sa"`
	NextStep         string `json:"next_step"`
	NextStepDate     string `json:"next_step_date"`
	CompanyName      string `json:"company_name"`
	AccountExecutive string `json:"account_executive"`
	// DecisionCriteria is the MEDDPICC decision-criteria note, as markdown,
	// with the SA's strength rating. Elastic-internal analysis: it informs
	// the transcript draft but never becomes customer-visible text.
	DecisionCriteria         string `json:"decision_criteria"`
	DecisionCriteriaStrength string `json:"decision_criteria_strength"`
}

type Person struct {
	ID       string `json:"id"`
	Name     string `json:"name"`
	JobTitle string `json:"job_title"`
	Email    string `json:"email"`
	Company  string `json:"company"`
}

type DealRole struct {
	ID           string `json:"id"`
	RoleType     string `json:"role_type"`
	Influence    string `json:"influence"`
	Relationship string `json:"relationship"`
	Person       Person `json:"person"`
}

// Call is an saEngagement: one meeting the SA logged against the deal.
type Call struct {
	ID            string     `json:"id"`
	Name          string     `json:"name"`
	Date          string     `json:"date"`
	Type          string     `json:"type"`
	Status        string     `json:"status"`
	HasTranscript bool       `json:"has_transcript"`
	// TranscriptChars is the loaded transcript's length, filled only for the
	// panel (see Client.TranscriptSizes) so a draft's selection can be kept
	// under the size limit before it is sent.
	TranscriptChars int        `json:"transcript_chars"`
	Attendees       []Attendee `json:"attendees"`
}

type Attendee struct {
	Name     string `json:"name"`
	PersonID string `json:"person_id"`
}

// Claim is a capabilityClaim: something said about what Elastic can do,
// awaiting verification. That is a requirement-shaped thing -- it has to be
// proven.
type Claim struct {
	ID       string `json:"id"`
	Name     string `json:"name"`
	Context  string `json:"context"`
	Status   string `json:"status"`
	RaisedAt string `json:"raised_at"`
}

// Signal is a productSignal: a gap or feature request the customer raised.
type Signal struct {
	ID       string `json:"id"`
	Name     string `json:"name"`
	Area     string `json:"area"`
	Priority string `json:"priority"`
	Status   string `json:"status"`
}

// Context is everything an engagement can see in Twenty, all of it reached
// through the linked evaluation's opportunity.
type Context struct {
	Evaluation Evaluation `json:"evaluation"`
	Roles      []DealRole `json:"roles"`
	Calls      []Call     `json:"calls"`
	Claims     []Claim    `json:"claims"`
	Signals    []Signal   `json:"signals"`
}

// Writeback is the whole of what Touchstone writes. Empty fields are left
// alone, so a caller that has nothing to say about the outcome cannot clear
// one somebody recorded by hand.
type Writeback struct {
	Outcome       string // CRITERIA_MET | CRITERIA_NOT_MET, or "" to leave it
	ActualEndDate string // YYYY-MM-DD, or "" to leave it
}

// Client talks to Twenty's GraphQL API with a workspace API key.
type Client struct {
	base string
	key  string
	http *http.Client
}

func New(baseURL, apiKey string) *Client {
	return &Client{
		base: strings.TrimRight(baseURL, "/"),
		key:  apiKey,
		http: &http.Client{Timeout: 30 * time.Second},
	}
}

// conn is Twenty's relay-style connection wrapper.
type conn[T any] struct {
	Edges []struct {
		Node T `json:"node"`
	} `json:"edges"`
}

func (c conn[T]) nodes() []T {
	out := make([]T, 0, len(c.Edges))
	for _, e := range c.Edges {
		out = append(out, e.Node)
	}
	return out
}

type fullName struct {
	FirstName string `json:"firstName"`
	LastName  string `json:"lastName"`
}

func (n *fullName) String() string {
	if n == nil {
		return ""
	}
	return strings.TrimSpace(n.FirstName + " " + n.LastName)
}

func (c *Client) gql(ctx context.Context, query string, vars map[string]any, out any) error {
	body, err := json.Marshal(map[string]any{"query": query, "variables": vars})
	if err != nil {
		return err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.base+"/graphql", bytes.NewReader(body))
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", "Bearer "+c.key)
	resp, err := c.http.Do(req)
	if err != nil {
		return fmt.Errorf("twenty: %w", err)
	}
	defer resp.Body.Close()
	raw, err := io.ReadAll(io.LimitReader(resp.Body, 64<<20))
	if err != nil {
		return fmt.Errorf("twenty: read response: %w", err)
	}
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("twenty: HTTP %d: %s", resp.StatusCode, truncate(string(raw), 300))
	}
	// Twenty answers rate limits and bad queries with HTTP 200 and an errors
	// array, so the status code alone proves nothing.
	var env struct {
		Data   json.RawMessage `json:"data"`
		Errors []struct {
			Message string `json:"message"`
		} `json:"errors"`
	}
	if err := json.Unmarshal(raw, &env); err != nil {
		return fmt.Errorf("twenty: decode: %w", err)
	}
	if len(env.Errors) > 0 {
		return fmt.Errorf("twenty: %s", env.Errors[0].Message)
	}
	return json.Unmarshal(env.Data, out)
}

func truncate(s string, n int) string {
	if len(s) <= n {
		return s
	}
	return s[:n] + "…"
}

func (c *Client) SearchEvaluations(ctx context.Context, q string) ([]EvaluationSummary, error) {
	var out struct {
		TechnicalEvaluations conn[struct {
			ID             string `json:"id"`
			Name           string `json:"name"`
			EvaluationType string `json:"evaluationType"`
			Opportunity    *struct {
				Name string `json:"name"`
			} `json:"opportunity"`
		}] `json:"technicalEvaluations"`
	}
	// Search the evaluation name; most evaluations are named for the deal, so
	// this also finds them by customer. An empty q matches every evaluation,
	// which is how the picker lists them all before anything is typed.
	err := c.gql(ctx, `query($q: String!) {
	  technicalEvaluations(first: 200, filter: {name: {ilike: $q}}, orderBy: {name: AscNullsLast}) {
	    edges { node { id name evaluationType opportunity { name } } } } }`,
		map[string]any{"q": "%" + strings.TrimSpace(q) + "%"}, &out)
	if err != nil {
		return nil, err
	}
	res := []EvaluationSummary{}
	for _, n := range out.TechnicalEvaluations.nodes() {
		s := EvaluationSummary{ID: n.ID, Name: n.Name, EvaluationType: n.EvaluationType}
		if n.Opportunity != nil {
			s.OpportunityName = n.Opportunity.Name
		}
		res = append(res, s)
	}
	return res, nil
}

// ErrNotFound is returned when the evaluation does not exist (or the key
// cannot see it).
var ErrNotFound = fmt.Errorf("twenty: evaluation not found")

// uuidRE matches Twenty's record ids. Twenty rejects a malformed id with a
// validation error, which a caller would otherwise read as an outage.
var uuidRE = regexp.MustCompile(`^[0-9a-fA-F]{8}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{12}$`)

// Evaluation reads one evaluation and its opportunity.
func (c *Client) Evaluation(ctx context.Context, id string) (Evaluation, error) {
	if !uuidRE.MatchString(id) {
		return Evaluation{}, ErrNotFound
	}
	var out struct {
		TechnicalEvaluation *struct {
			ID                   string `json:"id"`
			Name                 string `json:"name"`
			EvaluationType       string `json:"evaluationType"`
			PlannedEndDate       string `json:"plannedEndDate"`
			ActualEndDate        string `json:"actualEndDate"`
			Outcome              string `json:"outcome"`
			CriteriaDocumentedAt string `json:"criteriaDocumentedAt"`
			CriteriaConfirmedAt  string `json:"criteriaConfirmedAt"`
			Opportunity          *struct {
				ID        string `json:"id"`
				Name      string `json:"name"`
				Stage     string `json:"stage"`
				CloseDate string `json:"closeDate"`
				Amount    *struct {
					AmountMicros int64  `json:"amountMicros"`
					CurrencyCode string `json:"currencyCode"`
				} `json:"amount"`
				AEOwner      string `json:"aeOwner"`
				PrimarySA    string `json:"primarySa"`
				NextStep     string `json:"nextStep"`
				NextStepDate string `json:"nextStepDate"`
				Company      *struct {
					Name string `json:"name"`
				} `json:"company"`
				AccountExecutive *struct {
					Name *fullName `json:"name"`
				} `json:"accountExecutive"`
				DecisionCriteria *struct {
					Markdown string `json:"markdown"`
				} `json:"meddpiccDecisionCriteria"`
				DecisionCriteriaStrength string `json:"meddpiccDecisionCriteriaStrength"`
			} `json:"opportunity"`
		} `json:"technicalEvaluation"`
	}
	// One-to-many relations cannot nest in Twenty's GraphQL, so this reads only
	// the evaluation and its many-to-one opportunity; Context fetches the lists
	// as separate root fields.
	err := c.gql(ctx, `query($id: UUID!) {
	  technicalEvaluation(filter: {id: {eq: $id}}) {
	    id name evaluationType plannedEndDate actualEndDate outcome criteriaDocumentedAt criteriaConfirmedAt
	    opportunity { id name stage closeDate amount { amountMicros currencyCode } aeOwner primarySa
	      nextStep nextStepDate company { name } accountExecutive { name { firstName lastName } }
	      meddpiccDecisionCriteria { markdown } meddpiccDecisionCriteriaStrength } } }`,
		map[string]any{"id": id}, &out)
	if err != nil {
		// A single-record query for a missing id is an error, not a null.
		if strings.Contains(err.Error(), "Record not found") {
			return Evaluation{}, ErrNotFound
		}
		return Evaluation{}, err
	}
	e := out.TechnicalEvaluation
	if e == nil {
		return Evaluation{}, ErrNotFound
	}
	ev := Evaluation{
		ID: e.ID, Name: e.Name, EvaluationType: e.EvaluationType,
		PlannedEndDate: e.PlannedEndDate, ActualEndDate: e.ActualEndDate, Outcome: e.Outcome,
		CriteriaDocumentedAt: e.CriteriaDocumentedAt, CriteriaConfirmedAt: e.CriteriaConfirmedAt,
	}
	if o := e.Opportunity; o != nil {
		ev.Opportunity = Opportunity{
			ID: o.ID, Name: o.Name, Stage: o.Stage, CloseDate: o.CloseDate,
			AEOwner: o.AEOwner, PrimarySA: o.PrimarySA, NextStep: o.NextStep, NextStepDate: o.NextStepDate,
		}
		if o.Amount != nil {
			ev.Opportunity.AmountMicros, ev.Opportunity.Currency = o.Amount.AmountMicros, o.Amount.CurrencyCode
		}
		if o.Company != nil {
			ev.Opportunity.CompanyName = o.Company.Name
		}
		if o.AccountExecutive != nil {
			ev.Opportunity.AccountExecutive = o.AccountExecutive.Name.String()
		}
		if o.DecisionCriteria != nil {
			ev.Opportunity.DecisionCriteria = strings.TrimSpace(o.DecisionCriteria.Markdown)
		}
		ev.Opportunity.DecisionCriteriaStrength = o.DecisionCriteriaStrength
	}
	return ev, nil
}

func (c *Client) Context(ctx context.Context, evaluationID string) (Context, error) {
	ev, err := c.Evaluation(ctx, evaluationID)
	if err != nil {
		return Context{}, err
	}
	cx := Context{Evaluation: ev, Roles: []DealRole{}, Calls: []Call{}, Claims: []Claim{}, Signals: []Signal{}}
	if ev.Opportunity.ID == "" {
		return cx, nil
	}

	type personNode struct {
		ID       string    `json:"id"`
		Name     *fullName `json:"name"`
		JobTitle string    `json:"jobTitle"`
		Emails   *struct {
			PrimaryEmail string `json:"primaryEmail"`
		} `json:"emails"`
		Company *struct {
			Name string `json:"name"`
		} `json:"company"`
	}
	var out struct {
		DealRoles conn[struct {
			ID           string      `json:"id"`
			RoleType     string      `json:"roleType"`
			Influence    string      `json:"influence"`
			Relationship string      `json:"relationship"`
			Person       *personNode `json:"person"`
		}] `json:"dealRoles"`
		SAEngagements conn[struct {
			ID               string `json:"id"`
			Name             string `json:"name"`
			Date             string `json:"date"`
			EngagementType   string `json:"engagementType"`
			Status           string `json:"status"`
			SourceTranscript string `json:"sourceTranscript"`
		}] `json:"saEngagements"`
		CapabilityClaims conn[struct {
			ID                 string `json:"id"`
			Name               string `json:"name"`
			ClaimContext       string `json:"claimContext"`
			VerificationStatus string `json:"verificationStatus"`
			RaisedAt           string `json:"raisedAt"`
		}] `json:"capabilityClaims"`
		ProductSignals conn[struct {
			ID                 string `json:"id"`
			Name               string `json:"name"`
			Area               string `json:"area"`
			PriorityToCustomer string `json:"priorityToCustomer"`
			SignalStatus       string `json:"signalStatus"`
		}] `json:"productSignals"`
	}
	err = c.gql(ctx, `query($opp: UUID!) {
	  dealRoles(first: 200, filter: {opportunityId: {eq: $opp}}) { edges { node {
	    id roleType influence relationship
	    person { id name { firstName lastName } jobTitle emails { primaryEmail } company { name } } } } }
	  saEngagements(first: 200, filter: {opportunityId: {eq: $opp}}, orderBy: {date: DescNullsLast}) { edges { node {
	    id name date engagementType status sourceTranscript } } }
	  capabilityClaims(first: 200, filter: {opportunityId: {eq: $opp}}, orderBy: {raisedAt: DescNullsLast}) { edges { node {
	    id name claimContext verificationStatus raisedAt } } }
	  productSignals(first: 200, filter: {opportunityId: {eq: $opp}}) { edges { node {
	    id name area priorityToCustomer signalStatus } } } }`,
		map[string]any{"opp": ev.Opportunity.ID}, &out)
	if err != nil {
		return Context{}, err
	}

	for _, r := range out.DealRoles.nodes() {
		dr := DealRole{ID: r.ID, RoleType: r.RoleType, Influence: r.Influence, Relationship: r.Relationship}
		if p := r.Person; p != nil {
			dr.Person = Person{ID: p.ID, Name: p.Name.String(), JobTitle: p.JobTitle}
			if p.Emails != nil {
				dr.Person.Email = p.Emails.PrimaryEmail
			}
			if p.Company != nil {
				dr.Person.Company = p.Company.Name
			}
		}
		cx.Roles = append(cx.Roles, dr)
	}
	callIDs := []string{}
	byID := map[string]int{}
	for _, e := range out.SAEngagements.nodes() {
		byID[e.ID] = len(cx.Calls)
		callIDs = append(callIDs, e.ID)
		cx.Calls = append(cx.Calls, Call{
			ID: e.ID, Name: e.Name, Date: e.Date, Type: e.EngagementType, Status: e.Status,
			HasTranscript: strings.TrimSpace(e.SourceTranscript) != "", Attendees: []Attendee{},
		})
	}
	for _, cl := range out.CapabilityClaims.nodes() {
		cx.Claims = append(cx.Claims, Claim{
			ID: cl.ID, Name: cl.Name, Context: cl.ClaimContext, Status: cl.VerificationStatus, RaisedAt: cl.RaisedAt,
		})
	}
	for _, s := range out.ProductSignals.nodes() {
		cx.Signals = append(cx.Signals, Signal{
			ID: s.ID, Name: s.Name, Area: s.Area, Priority: s.PriorityToCustomer, Status: s.SignalStatus,
		})
	}

	if len(callIDs) > 0 {
		var att struct {
			EngagementAttendees conn[struct {
				Name         string `json:"name"`
				EngagementID string `json:"engagementId"`
				Person       *struct {
					ID   string    `json:"id"`
					Name *fullName `json:"name"`
				} `json:"person"`
			}] `json:"engagementAttendees"`
		}
		if err := c.gql(ctx, `query($ids: [UUID!]) {
		  engagementAttendees(first: 1000, filter: {engagementId: {in: $ids}}) { edges { node {
		    name engagementId person { id name { firstName lastName } } } } } }`,
			map[string]any{"ids": callIDs}, &att); err != nil {
			return Context{}, err
		}
		for _, a := range att.EngagementAttendees.nodes() {
			i, ok := byID[a.EngagementID]
			if !ok {
				continue
			}
			at := Attendee{Name: attendeeName(a.Name)}
			if a.Person != nil {
				at.PersonID = a.Person.ID
				if n := a.Person.Name.String(); n != "" {
					at.Name = n
				}
			}
			cx.Calls[i].Attendees = append(cx.Calls[i].Attendees, at)
		}
	}
	return cx, nil
}

// attendeeName strips the "<meeting> · " prefix ~/crm writes into an
// attendee row's display name, leaving the person.
func attendeeName(s string) string {
	if i := strings.LastIndex(s, " · "); i >= 0 {
		return strings.TrimSpace(s[i+len(" · "):])
	}
	return strings.TrimSpace(s)
}

// Transcripts returns the transcript text for each call that has one. A call
// whose text has not been loaded into Twenty is simply absent from the map.
func (c *Client) Transcripts(ctx context.Context, callIDs []string) (map[string]string, error) {
	res := map[string]string{}
	if len(callIDs) == 0 {
		return res, nil
	}
	var out struct {
		SAEngagements conn[struct {
			ID             string `json:"id"`
			TranscriptText string `json:"transcriptText"`
		}] `json:"saEngagements"`
	}
	if err := c.gql(ctx, `query($ids: [UUID!]) {
	  saEngagements(first: 200, filter: {id: {in: $ids}}) { edges { node { id transcriptText } } } }`,
		map[string]any{"ids": callIDs}, &out); err != nil {
		return nil, err
	}
	for _, n := range out.SAEngagements.nodes() {
		if strings.TrimSpace(n.TranscriptText) != "" {
			res[n.ID] = n.TranscriptText
		}
	}
	return res, nil
}

// TranscriptSizes reports each loaded transcript's length. Twenty's API has no
// length function, so this reads the text and keeps only its size; on the
// Pi's local network that is a megabyte or so for a large deal.
func (c *Client) TranscriptSizes(ctx context.Context, callIDs []string) (map[string]int, error) {
	texts, err := c.Transcripts(ctx, callIDs)
	if err != nil {
		return nil, err
	}
	sizes := make(map[string]int, len(texts))
	for id, t := range texts {
		sizes[id] = len(t)
	}
	return sizes, nil
}

func (c *Client) RecordOutcome(ctx context.Context, evaluationID string, w Writeback) error {
	data := map[string]any{}
	if w.Outcome != "" {
		data["outcome"] = w.Outcome
	}
	if w.ActualEndDate != "" {
		data["actualEndDate"] = w.ActualEndDate
	}
	if len(data) == 0 {
		return nil
	}
	var out struct {
		UpdateTechnicalEvaluation *struct {
			ID string `json:"id"`
		} `json:"updateTechnicalEvaluation"`
	}
	return c.gql(ctx, `mutation($id: UUID!, $data: TechnicalEvaluationUpdateInput!) {
	  updateTechnicalEvaluation(id: $id, data: $data) { id } }`,
		map[string]any{"id": evaluationID, "data": data}, &out)
}
