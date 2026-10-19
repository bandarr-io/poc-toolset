// Package store is the only path to the database. Every read of engagement data
// goes through a function that takes the acting user, so a query cannot be written
// without deciding what the caller is allowed to see.
package store

import (
	"database/sql"
	"errors"
	"time"
)

type Role string

const (
	RoleAdmin    Role = "elastic_admin"
	RoleOperator Role = "elastic_operator"
	// RoleViewer is read-only staff: leadership who need portfolio and
	// cross-engagement visibility and must not be able to change anything.
	RoleViewer   Role = "elastic_viewer"
	RoleCustomer Role = "customer_user"
)

// MembershipRole is a person's role on one engagement, independent of their
// global role. Staff are owner/contributor/observer; customers are
// signatory/viewer.
type MembershipRole string

const (
	// MemOwner may do everything on the engagement, including membership,
	// lifecycle, and deletion.
	MemOwner MembershipRole = "owner"
	// MemContributor edits the content but not the engagement itself.
	MemContributor MembershipRole = "contributor"
	// MemObserver is staff read-only: sees everything including internal
	// notes, changes nothing.
	MemObserver MembershipRole = "observer"
	// MemSignatory is a customer who may confirm requirements and formally
	// accept the final report.
	MemSignatory MembershipRole = "signatory"
	// MemViewer is a customer who reads and comments only.
	MemViewer MembershipRole = "viewer"
)

// CanEdit reports whether this membership permits changing engagement content.
func (m MembershipRole) CanEdit() bool { return m == MemOwner || m == MemContributor }

// CanAdminister reports whether it permits membership, lifecycle, and deletion.
func (m MembershipRole) CanAdminister() bool { return m == MemOwner }

// CanSign reports whether a customer holding it may confirm requirements and
// accept the report. That authority is the record's whole value, so it is
// granted deliberately rather than to every customer account.
func (m MembershipRole) CanSign() bool { return m == MemSignatory }

func (m MembershipRole) ValidForStaff() bool {
	return m == MemOwner || m == MemContributor || m == MemObserver
}

func (m MembershipRole) ValidForCustomer() bool {
	return m == MemSignatory || m == MemViewer
}

func (r Role) Valid() bool {
	switch r {
	case RoleAdmin, RoleOperator, RoleViewer, RoleCustomer:
		return true
	}
	return false
}

// IsElastic reports whether the role belongs to Elastic staff rather than a
// customer. Staff see internal notes and the shared surfaces; it says nothing
// about whether they may change anything -- see CanAuthor.
func (r Role) IsElastic() bool {
	return r == RoleAdmin || r == RoleOperator || r == RoleViewer
}

// CanAuthor reports whether the global role may create or change engagement
// content at all. Read-only staff cannot, wherever they are a member.
func (r Role) CanAuthor() bool { return r == RoleAdmin || r == RoleOperator }

var (
	// ErrConflict: the row changed since the caller last saw it. Surfaced as
	// HTTP 409 so the client can refresh instead of silently clobbering.
	ErrConflict = errors.New("changed by someone else since you loaded it")

	// ErrLocked means the engagement is closed or archived. Its record must
	// keep matching the report archived from it; reopening lifts the lock.
	ErrLocked = errors.New("this engagement is closed; set it back to active to make changes")

	ErrNotFound      = errors.New("not found")
	ErrNotAllowed    = errors.New("not allowed")
	ErrEmailTaken    = errors.New("an account with that email already exists")
	ErrNotInvited    = errors.New("that email is not on the allowlist")
	ErrInviteUsed    = errors.New("that invitation has already been used")
	ErrInviteExpired = errors.New("that invitation has expired")
)

type User struct {
	ID          string
	Email       string
	DisplayName string
	Role        Role
	Status      string
	LastLoginAt sql.NullTime
	CreatedAt   time.Time
	// DigestOptOut silences the scheduled weekly mail for this person. It
	// changes nothing about what they can see or do.
	DigestOptOut bool
}

func (u User) IsAdmin() bool { return u.Role == RoleAdmin }

type POC struct {
	ID                string
	CustomerName      string
	Slug              string
	Status            string
	UniversalPassFail string
	StartedOn         sql.NullTime
	ClosedOn          sql.NullTime
	TargetCloseOn     sql.NullTime
	CreatedAt         time.Time
	IsTemplate        bool
}

type Invite struct {
	ID        string
	Email     string
	Role      Role
	POCID     sql.NullString
	ExpiresAt sql.NullTime
}

// AuditEntry is what gets written to the permanent record.
type AuditEntry struct {
	ActorID    string
	ActorEmail string
	POCID      string
	Action     string
	EntityType string
	EntityID   string
	Detail     map[string]any
	IP         string
}

// ---------------------------------------------------------------- content model

type Team struct {
	ID           string
	POCID        string
	Code         string
	Name         string
	PrimaryFocus string
	Position     int
}

type Section struct {
	ID       string
	POCID    string
	Name     string
	Position int
}

// Requirement keeps fit, demonstration, and customer confirmation as three
// separate states. Collapsing them is the specific failure of the spreadsheet
// this product replaces.
type Requirement struct {
	ID          string
	POCID       string
	SectionID   string
	Capability  string
	Description string

	// ElasticOnlyNotes must never reach a customer_user. Shape responses with
	// PublicRequirement, which takes the viewer and drops this field for them.
	ElasticOnlyNotes string

	Fit            string
	Demonstrable   string
	DemoPlan       string
	DemonstratedOn sql.NullTime

	ReviewedInternal bool

	CustomerConfirmation string
	ConfirmedBy          sql.NullString
	ConfirmedAt          sql.NullTime

	Priority    string
	IsUniversal bool
	Position    int
	UpdatedAt   time.Time

	// TeamCodes is populated by list and get, not stored on the row.
	TeamCodes []string
}

type UseCase struct {
	ID                      string
	POCID                   string
	Ref                     string
	Name                    string
	ElasticFeatureAlignment string
	POCExample              string
	AdditionalNotes         string
	Position                int
	UpdatedAt               time.Time
	// RequirementIDs are the requirements this use case exercises. Populated on
	// list/get; written through SetUseCaseRequirements.
	RequirementIDs []string
	// Depth is computed from the ref against the other refs in the engagement:
	// "1.1" sits at depth 1 when a "1.0" (or "1") exists, "1.1.1" at depth 2
	// when "1.1" exists, and so on. An orphan ref stays at depth 0 -- hierarchy
	// is opt-in, and legacy numbering renders flat rather than mis-indented.
	Depth int
}

// Valid value sets, mirrored by CHECK constraints in migration 00003. Kept here
// so the API can reject bad input with a useful message instead of surfacing a
// database error.
var (
	ValidFit          = []string{"unknown", "exceeds", "meets", "partial", "no"}
	ValidDemonstrable = []string{"unknown", "yes", "no"}
	ValidConfirmation = []string{"pending", "confirmed", "rejected"}
	ValidPriority     = []string{"unset", "low", "medium", "medium_high", "high", "very_high", "critical"}
)

func OneOf(v string, allowed []string) bool {
	for _, a := range allowed {
		if v == a {
			return true
		}
	}
	return false
}

// RequirementInput carries the writable fields. A nil pointer means "leave
// unchanged", which lets a PATCH update one field without clobbering the rest.
type RequirementInput struct {
	// ExpectedUpdatedAt, when set, makes the update conditional: if the row has
	// changed since this timestamp the update fails with ErrConflict. Guards
	// two people editing the same prose on blur-save.
	ExpectedUpdatedAt *time.Time

	SectionID        *string
	Capability       *string
	Description      *string
	ElasticOnlyNotes *string
	Fit              *string
	Demonstrable     *string
	DemoPlan         *string
	DemonstratedOn   *string // ISO date, or "" to clear
	ReviewedInternal *bool
	Priority         *string
	IsUniversal      *bool
	Position         *int
	TeamCodes        *[]string
}

type Comment struct {
	ID            string
	POCID         string
	RequirementID sql.NullString
	QuestionID    sql.NullString
	AuthorID      sql.NullString
	AuthorEmail   string
	AuthorName    string
	Body          string
	CreatedAt     time.Time
}

// SectionScore is one row of the scorecard: the counts for a single section.
type SectionScore struct {
	SectionID    string
	Name         string
	Position     int
	Total        int
	FitMeets     int // meets or exceeds
	Demonstrated int
	Confirmed    int
	Rejected     int
	Reviewed     int
}

// Scorecard is the Overall Metrics sheet, computed rather than typed. Nothing
// here is stored; every number is a query against the current rows.
type Scorecard struct {
	Total        int
	FitMeets     int // meets or exceeds
	Demonstrated int
	Confirmed    int
	Rejected     int
	Reviewed     int

	// The small set of requirements that decide the engagement.
	UniversalTotal        int
	UniversalConfirmed    int
	UniversalDemonstrated int
	// pass | fail | pending | undefined
	Verdict string

	Sections   []SectionScore
	ByPriority map[string]int
	ByTeam     []TeamScore
}

type TeamScore struct {
	Code      string
	Name      string
	Total     int
	Confirmed int
}

// Meeting is any scheduled session on the engagement: a demo, a discovery
// call, a workshop, a checkpoint, a QBR. It carries the requirements it
// covers so that delivering a demo can move the scorecard -- which only
// Kind "demo" ever does.
type Meeting struct {
	ID             string
	POCID          string
	Title          string
	Kind           string
	InternalOnly   bool
	ScheduledFor   sql.NullTime
	DurationMins   int
	Status         string
	Location       string
	Notes          string
	DeliveredOn    sql.NullTime
	SeriesID       sql.NullString
	RequirementIDs []string
	Attendees      []Attendee
}

// MeetingSeries is the shape a repeating meeting shares across its occurrences.
// The occurrences themselves are ordinary Meeting rows -- each one has its own
// attendees, notes, and delivered status -- so nothing downstream needs to know
// a meeting came from a series except the places that would otherwise show the
// same thing twenty times.
type MeetingSeries struct {
	ID           string
	POCID        string
	Title        string
	Kind         string
	InternalOnly bool
	Location     string
	DurationMins int
	Frequency    string
	Step         int
	Weekdays     []int
	StartsOn     time.Time
	EndsOn       time.Time
	TimeOfDay    string
	Timezone     string
	CreatedAt    time.Time

	// Computed, never stored: rollups are always a query.
	Occurrences int
	NextAt      sql.NullTime
}

// MeetingSeriesInput is what an author supplies. Every field is required --
// unlike a meeting, a series cannot be created empty and filled in later,
// because there is nothing to generate from until the pattern is complete.
type MeetingSeriesInput struct {
	Title        string
	Kind         string
	InternalOnly bool
	Location     string
	DurationMins int
	Frequency    string
	Step         int
	Weekdays     []int
	StartsOn     string
	EndsOn       string
	TimeOfDay    string
	Timezone     string
}

// Stakeholder is one person on the engagement's cast list: the roster
// attendance is ticked off against. POC-scoped -- these are one customer's
// people, so there is no shared-library case here.
type Stakeholder struct {
	ID        string
	POCID     string
	Name      string
	Email     string
	Role      string
	OrgSide   string
	TeamID    sql.NullString
	CreatedAt time.Time
	UpdatedAt time.Time

	// Meetings attended, computed in a query and never stored.
	Attended int
}

// StakeholderInput carries writable fields; a nil pointer leaves the field
// alone, so one field can change without the caller resending the rest.
type StakeholderInput struct {
	Name    *string
	Email   *string
	Role    *string
	OrgSide *string
	TeamID  *string // "" clears the assignment
}

// Attendee is one person in the room. It either points at a stakeholder, in
// which case the roster is the single source of the name, email, role, and
// side -- or it carries its own name, for someone who turned up without being
// on the list. Both paths are real, so neither is the special case.
type Attendee struct {
	ID            string
	Name          string
	Email         string
	Role          string
	OrgSide       string
	StakeholderID sql.NullString
	UserID        sql.NullString
}

// Question is something that needs an answer but nothing demonstrated. It is
// deliberately not a requirement (it has no fit and must stay out of the
// scorecard) and not an action item (an action item has nowhere to put the
// answer, and the report renders actions only as gaps).
type Question struct {
	ID       string
	POCID    string
	Question string
	Context  string
	Answer   string
	// ElasticOnlyNotes leaves the server through PublicQuestion and nowhere
	// else, exactly as a requirement's does.
	ElasticOnlyNotes string
	OwnerSide        string
	Status           string
	DueOn            sql.NullTime
	AnsweredByName   string
	AnsweredAt       sql.NullTime
	RequirementID    sql.NullString
	Position         int
	CreatedAt        time.Time
	UpdatedAt        time.Time
}

// ActionItem is a task or blocker. OwnerSide records which side owes the work.
type ActionItem struct {
	ID            string
	POCID         string
	Title         string
	Detail        string
	OwnerSide     string
	OwnerName     string
	Status        string
	DueOn         sql.NullTime
	RequirementID sql.NullString
	CompletedAt   sql.NullTime
	CreatedAt     time.Time
}

var (
	ValidMeetingStatus  = []string{"scheduled", "delivered", "cancelled"}
	ValidMeetingKind    = []string{"demo", "discovery", "workshop", "checkpoint", "qbr", "office_hours"}
	ValidFrequency      = []string{"daily", "weekly", "monthly"}
	ValidActionStatus   = []string{"open", "blocked", "done"}
	ValidOwnerSide      = []string{"elastic", "customer"}
	ValidOrgSide        = []string{"elastic", "customer", "partner"}
	ValidQuestionStatus = []string{"open", "answered", "deferred"}
)

// WeeklySync is the "what do we talk about on Thursday" view: everything that is
// due, overdue, or waiting on somebody. Derived on request, never stored.
type WeeklySync struct {
	Upcoming          []Meeting
	RecentlyDelivered []Meeting
	OverdueItems      []ActionItem
	OpenItems         []ActionItem
	BlockedItems      []ActionItem
	// Questions still waiting on an answer, soonest due first. The other half
	// of "who owes us what" alongside the action items.
	UnansweredQuestions []Question
	// Shown to the customer but not yet confirmed -- the queue that decides the
	// engagement, and the thing most likely to be forgotten.
	AwaitingConfirmation []Requirement
}

// CatalogEntry is a reusable requirement or use case, promoted out of an
// engagement. Deliberately not POC-scoped -- see migration 00006.
type CatalogEntry struct {
	ID          string
	Kind        string
	Title       string
	Description string
	DemoPlan    string
	Fit         string
	SectionHint string
	SourcePOCID sql.NullString
	AddedByName string
	TimesUsed   int
	CreatedAt   time.Time
}

var ValidCatalogKind = []string{"requirement", "use_case", "question"}
