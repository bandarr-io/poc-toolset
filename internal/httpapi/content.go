package httpapi

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"time"

	"github.com/bandarr-io/poc-toolset/internal/store"
)

// PublicRequirement shapes a requirement for a specific viewer. It takes the user
// precisely so the Elastic-only notes rule is applied in one place rather than
// being remembered at every call site.
func PublicRequirement(viewer store.User, r store.Requirement) map[string]any {
	out := map[string]any{
		"id":                    r.ID,
		"section_id":            r.SectionID,
		"capability":            r.Capability,
		"description":           r.Description,
		"fit":                   r.Fit,
		"demonstrable":          r.Demonstrable,
		"demo_plan":             r.DemoPlan,
		"reviewed_internal":     r.ReviewedInternal,
		"customer_confirmation": r.CustomerConfirmation,
		"priority":              r.Priority,
		"is_universal":          r.IsUniversal,
		"position":              r.Position,
		"team_codes":            orEmpty(r.TeamCodes),
		"updated_at":            r.UpdatedAt,
	}
	if r.DemonstratedOn.Valid {
		out["demonstrated_on"] = r.DemonstratedOn.Time.Format("2006-01-02")
	} else {
		out["demonstrated_on"] = nil
	}
	if r.ConfirmedAt.Valid {
		out["confirmed_at"] = r.ConfirmedAt.Time
	} else {
		out["confirmed_at"] = nil
	}
	// Internal notes are for Elastic staff only.
	if viewer.Role.IsElastic() {
		out["elastic_only_notes"] = r.ElasticOnlyNotes
	}
	return out
}

func orEmpty(s []string) []string {
	if s == nil {
		return []string{}
	}
	return s
}

func publicTeam(t store.Team) map[string]any {
	return map[string]any{
		"id": t.ID, "code": t.Code, "name": t.Name,
		"primary_focus": t.PrimaryFocus, "position": t.Position,
	}
}

func publicSection(s store.Section) map[string]any {
	return map[string]any{"id": s.ID, "name": s.Name, "position": s.Position}
}

func publicUseCase(u store.UseCase) map[string]any {
	return map[string]any{
		"id": u.ID, "ref": u.Ref, "name": u.Name,
		"elastic_feature_alignment": u.ElasticFeatureAlignment,
		"poc_example":               u.POCExample,
		"additional_notes":          u.AdditionalNotes,
		"position":                  u.Position,
		"requirement_ids":           orEmpty(u.RequirementIDs),
		"depth":                     u.Depth,
		"updated_at":                u.UpdatedAt,
	}
}

// writeStoreErr maps store errors onto status codes in one place, so a new handler
// cannot accidentally turn a scoping failure into a 500.
func writeStoreErr(w http.ResponseWriter, err error, fallback string) {
	switch {
	case errors.Is(err, store.ErrNotFound):
		writeErr(w, http.StatusNotFound, "not found")
	case errors.Is(err, store.ErrNotAllowed):
		writeErr(w, http.StatusForbidden, "not permitted")
	case errors.Is(err, store.ErrConflict):
		writeErr(w, http.StatusConflict, err.Error())
	case errors.Is(err, store.ErrLocked):
		writeErr(w, http.StatusConflict, err.Error())
	default:
		writeErr(w, http.StatusBadRequest, firstNonEmpty(err.Error(), fallback))
	}
}

func firstNonEmpty(vals ...string) string {
	for _, v := range vals {
		if v != "" {
			return v
		}
	}
	return "request failed"
}

// ---------------------------------------------------------------- teams

func (a *API) listTeams(w http.ResponseWriter, r *http.Request) {
	u, _ := userFrom(r.Context())
	teams, err := a.store.ListTeams(r.Context(), u, r.PathValue("id"))
	if err != nil {
		writeStoreErr(w, err, "could not list teams")
		return
	}
	out := make([]map[string]any, 0, len(teams))
	for _, t := range teams {
		out = append(out, publicTeam(t))
	}
	writeJSON(w, http.StatusOK, map[string]any{"teams": out})
}

type teamReq struct {
	Code         string `json:"code"`
	Name         string `json:"name"`
	PrimaryFocus string `json:"primary_focus"`
	Position     int    `json:"position"`
}

func (a *API) createTeam(w http.ResponseWriter, r *http.Request) {
	u, _ := userFrom(r.Context())
	var req teamReq
	if err := decode(r, &req); err != nil {
		writeErr(w, http.StatusBadRequest, errBadInput.Error())
		return
	}
	pocID := r.PathValue("id")
	t, err := a.store.CreateTeam(r.Context(), u, pocID, store.Team{
		Code: req.Code, Name: req.Name, PrimaryFocus: req.PrimaryFocus, Position: req.Position,
	})
	if err != nil {
		writeStoreErr(w, err, "could not create team")
		return
	}
	a.audit(r.Context(), store.AuditEntry{
		ActorID: u.ID, ActorEmail: u.Email, POCID: pocID, Action: "team.create",
		EntityType: "team", EntityID: t.ID, Detail: map[string]any{"code": t.Code}, IP: a.clientIP(r),
	})
	writeJSON(w, http.StatusCreated, publicTeam(t))
}

func (a *API) updateTeam(w http.ResponseWriter, r *http.Request) {
	u, _ := userFrom(r.Context())
	var req teamReq
	if err := decode(r, &req); err != nil {
		writeErr(w, http.StatusBadRequest, errBadInput.Error())
		return
	}
	pocID := r.PathValue("id")
	t, err := a.store.UpdateTeam(r.Context(), u, pocID, r.PathValue("teamID"), store.Team{
		Name: req.Name, PrimaryFocus: req.PrimaryFocus, Position: req.Position,
	})
	if err != nil {
		writeStoreErr(w, err, "could not update team")
		return
	}
	a.audit(r.Context(), store.AuditEntry{
		ActorID: u.ID, ActorEmail: u.Email, POCID: pocID, Action: "team.update",
		EntityType: "team", EntityID: t.ID, IP: a.clientIP(r),
	})
	writeJSON(w, http.StatusOK, publicTeam(t))
}

func (a *API) deleteTeam(w http.ResponseWriter, r *http.Request) {
	a.deleteThing(w, r, "team", r.PathValue("teamID"), a.store.DeleteTeam)
}

// ---------------------------------------------------------------- sections

func (a *API) listSections(w http.ResponseWriter, r *http.Request) {
	u, _ := userFrom(r.Context())
	secs, err := a.store.ListSections(r.Context(), u, r.PathValue("id"))
	if err != nil {
		writeStoreErr(w, err, "could not list sections")
		return
	}
	out := make([]map[string]any, 0, len(secs))
	for _, s := range secs {
		out = append(out, publicSection(s))
	}
	writeJSON(w, http.StatusOK, map[string]any{"sections": out})
}

type sectionReq struct {
	Name     string `json:"name"`
	Position int    `json:"position"`
}

func (a *API) createSection(w http.ResponseWriter, r *http.Request) {
	u, _ := userFrom(r.Context())
	var req sectionReq
	if err := decode(r, &req); err != nil {
		writeErr(w, http.StatusBadRequest, errBadInput.Error())
		return
	}
	pocID := r.PathValue("id")
	s, err := a.store.CreateSection(r.Context(), u, pocID, store.Section{Name: req.Name, Position: req.Position})
	if err != nil {
		writeStoreErr(w, err, "could not create section")
		return
	}
	a.audit(r.Context(), store.AuditEntry{
		ActorID: u.ID, ActorEmail: u.Email, POCID: pocID, Action: "section.create",
		EntityType: "section", EntityID: s.ID, Detail: map[string]any{"name": s.Name}, IP: a.clientIP(r),
	})
	writeJSON(w, http.StatusCreated, publicSection(s))
}

func (a *API) updateSection(w http.ResponseWriter, r *http.Request) {
	u, _ := userFrom(r.Context())
	var req sectionReq
	if err := decode(r, &req); err != nil {
		writeErr(w, http.StatusBadRequest, errBadInput.Error())
		return
	}
	pocID := r.PathValue("id")
	s, err := a.store.UpdateSection(r.Context(), u, pocID, r.PathValue("sectionID"),
		store.Section{Name: req.Name, Position: req.Position})
	if err != nil {
		writeStoreErr(w, err, "could not update section")
		return
	}
	a.audit(r.Context(), store.AuditEntry{
		ActorID: u.ID, ActorEmail: u.Email, POCID: pocID, Action: "section.update",
		EntityType: "section", EntityID: s.ID, IP: a.clientIP(r),
	})
	writeJSON(w, http.StatusOK, publicSection(s))
}

func (a *API) deleteSection(w http.ResponseWriter, r *http.Request) {
	a.deleteThing(w, r, "section", r.PathValue("sectionID"), a.store.DeleteSection)
}

// ---------------------------------------------------------------- requirements

func (a *API) listRequirements(w http.ResponseWriter, r *http.Request) {
	u, _ := userFrom(r.Context())
	reqs, err := a.store.ListRequirements(r.Context(), u, r.PathValue("id"))
	if err != nil {
		writeStoreErr(w, err, "could not list requirements")
		return
	}
	out := make([]map[string]any, 0, len(reqs))
	for _, req := range reqs {
		out = append(out, PublicRequirement(u, req))
	}
	writeJSON(w, http.StatusOK, map[string]any{"requirements": out})
}

func (a *API) getRequirement(w http.ResponseWriter, r *http.Request) {
	u, _ := userFrom(r.Context())
	req, err := a.store.GetRequirement(r.Context(), u, r.PathValue("id"), r.PathValue("reqID"))
	if err != nil {
		writeStoreErr(w, err, "could not load requirement")
		return
	}
	writeJSON(w, http.StatusOK, PublicRequirement(u, req))
}

type createRequirementReq struct {
	SectionID  string `json:"section_id"`
	Capability string `json:"capability"`
}

func (a *API) createRequirement(w http.ResponseWriter, r *http.Request) {
	u, _ := userFrom(r.Context())
	var req createRequirementReq
	if err := decode(r, &req); err != nil {
		writeErr(w, http.StatusBadRequest, errBadInput.Error())
		return
	}
	pocID := r.PathValue("id")
	out, err := a.store.CreateRequirement(r.Context(), u, pocID, req.SectionID, req.Capability)
	if err != nil {
		writeStoreErr(w, err, "could not create requirement")
		return
	}
	a.audit(r.Context(), store.AuditEntry{
		ActorID: u.ID, ActorEmail: u.Email, POCID: pocID, Action: "requirement.create",
		EntityType: "requirement", EntityID: out.ID,
		Detail: map[string]any{"capability": out.Capability}, IP: a.clientIP(r),
	})
	writeJSON(w, http.StatusCreated, PublicRequirement(u, out))
}

// patchRequirementReq uses pointers so an absent field means "leave unchanged"
// rather than "set to zero".
type patchRequirementReq struct {
	ExpectedUpdatedAt *time.Time `json:"expected_updated_at"`
	SectionID         *string    `json:"section_id"`
	Capability        *string    `json:"capability"`
	Description       *string    `json:"description"`
	ElasticOnlyNotes  *string    `json:"elastic_only_notes"`
	Fit               *string    `json:"fit"`
	Demonstrable      *string    `json:"demonstrable"`
	DemoPlan          *string    `json:"demo_plan"`
	DemonstratedOn    *string    `json:"demonstrated_on"`
	ReviewedInternal  *bool      `json:"reviewed_internal"`
	Priority          *string    `json:"priority"`
	IsUniversal       *bool      `json:"is_universal"`
	Position          *int       `json:"position"`
	TeamCodes         *[]string  `json:"team_codes"`
}

func (a *API) patchRequirement(w http.ResponseWriter, r *http.Request) {
	u, _ := userFrom(r.Context())
	var req patchRequirementReq
	if err := decode(r, &req); err != nil {
		writeErr(w, http.StatusBadRequest, errBadInput.Error())
		return
	}
	pocID := r.PathValue("id")
	// The old row is fetched first so the audit entry can say what changed,
	// not merely that something did. Best-effort: history must never block
	// the edit itself.
	oldReq, _ := a.store.GetRequirement(r.Context(), u, pocID, r.PathValue("reqID"))
	out, err := a.store.UpdateRequirement(r.Context(), u, pocID, r.PathValue("reqID"), store.RequirementInput{
		ExpectedUpdatedAt: req.ExpectedUpdatedAt,
		SectionID:         req.SectionID, Capability: req.Capability, Description: req.Description,
		ElasticOnlyNotes: req.ElasticOnlyNotes, Fit: req.Fit, Demonstrable: req.Demonstrable,
		DemoPlan: req.DemoPlan, DemonstratedOn: req.DemonstratedOn,
		ReviewedInternal: req.ReviewedInternal, Priority: req.Priority,
		IsUniversal: req.IsUniversal, Position: req.Position, TeamCodes: req.TeamCodes,
	})
	if err != nil {
		writeStoreErr(w, err, "could not update requirement")
		return
	}
	a.audit(r.Context(), store.AuditEntry{
		ActorID: u.ID, ActorEmail: u.Email, POCID: pocID, Action: "requirement.update",
		EntityType: "requirement", EntityID: out.ID,
		Detail: map[string]any{"changes": requirementChanges(oldReq, out)}, IP: a.clientIP(r),
	})
	writeJSON(w, http.StatusOK, PublicRequirement(u, out))
}

// requirementChanges diffs two versions of a requirement into
// {field: [old, new]} for the audit detail -- the raw material of the
// field-level history. Prose is truncated: the history answers "who changed
// fit and when", not "diff the essay". Position is skipped as reorder noise.
func requirementChanges(o, n store.Requirement) map[string][2]string {
	ch := map[string][2]string{}
	add := func(field, ov, nv string) {
		if ov != nv {
			ch[field] = [2]string{clip(ov), clip(nv)}
		}
	}
	date := func(t sql.NullTime) string {
		if !t.Valid {
			return ""
		}
		return t.Time.Format("2006-01-02")
	}
	add("capability", o.Capability, n.Capability)
	add("description", o.Description, n.Description)
	add("internal notes", o.ElasticOnlyNotes, n.ElasticOnlyNotes)
	add("fit", o.Fit, n.Fit)
	add("demonstrable", o.Demonstrable, n.Demonstrable)
	add("demo plan", o.DemoPlan, n.DemoPlan)
	add("demonstrated on", date(o.DemonstratedOn), date(n.DemonstratedOn))
	add("reviewed internally", fmt.Sprintf("%t", o.ReviewedInternal), fmt.Sprintf("%t", n.ReviewedInternal))
	add("priority", o.Priority, n.Priority)
	add("key requirement", fmt.Sprintf("%t", o.IsUniversal), fmt.Sprintf("%t", n.IsUniversal))
	add("teams", strings.Join(o.TeamCodes, ", "), strings.Join(n.TeamCodes, ", "))
	if o.SectionID != n.SectionID && o.SectionID != "" {
		ch["section"] = [2]string{"", "moved"}
	}
	return ch
}

func clip(s string) string {
	if len(s) > 80 {
		return s[:77] + "..."
	}
	return s
}

func (a *API) deleteRequirement(w http.ResponseWriter, r *http.Request) {
	a.deleteThing(w, r, "requirement", r.PathValue("reqID"), a.store.DeleteRequirement)
}

type confirmReq struct {
	Confirmation string `json:"confirmation"`
}

// confirmRequirement is the one content write a customer may perform.
func (a *API) confirmRequirement(w http.ResponseWriter, r *http.Request) {
	u, _ := userFrom(r.Context())
	var req confirmReq
	if err := decode(r, &req); err != nil {
		writeErr(w, http.StatusBadRequest, errBadInput.Error())
		return
	}
	pocID := r.PathValue("id")
	out, err := a.store.ConfirmRequirement(r.Context(), u, pocID, r.PathValue("reqID"), req.Confirmation)
	if err != nil {
		writeStoreErr(w, err, "could not record confirmation")
		return
	}
	a.audit(r.Context(), store.AuditEntry{
		ActorID: u.ID, ActorEmail: u.Email, POCID: pocID, Action: "requirement.confirm",
		EntityType: "requirement", EntityID: out.ID,
		Detail: map[string]any{"confirmation": out.CustomerConfirmation}, IP: a.clientIP(r),
	})
	writeJSON(w, http.StatusOK, PublicRequirement(u, out))
}

// ---------------------------------------------------------------- use cases

func (a *API) listUseCases(w http.ResponseWriter, r *http.Request) {
	u, _ := userFrom(r.Context())
	ucs, err := a.store.ListUseCases(r.Context(), u, r.PathValue("id"))
	if err != nil {
		writeStoreErr(w, err, "could not list use cases")
		return
	}
	out := make([]map[string]any, 0, len(ucs))
	for _, uc := range ucs {
		out = append(out, publicUseCase(uc))
	}
	writeJSON(w, http.StatusOK, map[string]any{"use_cases": out})
}

type useCaseReq struct {
	ExpectedUpdatedAt       *time.Time `json:"expected_updated_at"`
	Ref                     string     `json:"ref"`
	Name                    string     `json:"name"`
	ElasticFeatureAlignment string     `json:"elastic_feature_alignment"`
	POCExample              string     `json:"poc_example"`
	AdditionalNotes         string     `json:"additional_notes"`
	Position                int        `json:"position"`
}

func (r useCaseReq) toStore() store.UseCase {
	return store.UseCase{
		Ref: r.Ref, Name: r.Name, ElasticFeatureAlignment: r.ElasticFeatureAlignment,
		POCExample: r.POCExample, AdditionalNotes: r.AdditionalNotes, Position: r.Position,
	}
}

func (a *API) createUseCase(w http.ResponseWriter, r *http.Request) {
	u, _ := userFrom(r.Context())
	var req useCaseReq
	if err := decode(r, &req); err != nil {
		writeErr(w, http.StatusBadRequest, errBadInput.Error())
		return
	}
	pocID := r.PathValue("id")
	uc, err := a.store.CreateUseCase(r.Context(), u, pocID, req.toStore())
	if err != nil {
		writeStoreErr(w, err, "could not create use case")
		return
	}
	a.audit(r.Context(), store.AuditEntry{
		ActorID: u.ID, ActorEmail: u.Email, POCID: pocID, Action: "usecase.create",
		EntityType: "use_case", EntityID: uc.ID, IP: a.clientIP(r),
	})
	writeJSON(w, http.StatusCreated, publicUseCase(uc))
}

func (a *API) updateUseCase(w http.ResponseWriter, r *http.Request) {
	u, _ := userFrom(r.Context())
	var req useCaseReq
	if err := decode(r, &req); err != nil {
		writeErr(w, http.StatusBadRequest, errBadInput.Error())
		return
	}
	pocID := r.PathValue("id")
	uc, err := a.store.UpdateUseCase(r.Context(), u, pocID, r.PathValue("ucID"), req.toStore(), req.ExpectedUpdatedAt)
	if err != nil {
		writeStoreErr(w, err, "could not update use case")
		return
	}
	a.audit(r.Context(), store.AuditEntry{
		ActorID: u.ID, ActorEmail: u.Email, POCID: pocID, Action: "usecase.update",
		EntityType: "use_case", EntityID: uc.ID, IP: a.clientIP(r),
	})
	writeJSON(w, http.StatusOK, publicUseCase(uc))
}

type ucLinksReq struct {
	RequirementIDs []string `json:"requirement_ids"`
}

// setUseCaseRequirements rewrites which requirements a use case exercises.
func (a *API) setUseCaseRequirements(w http.ResponseWriter, r *http.Request) {
	u, _ := userFrom(r.Context())
	var req ucLinksReq
	if err := decode(r, &req); err != nil {
		writeErr(w, http.StatusBadRequest, errBadInput.Error())
		return
	}
	pocID := r.PathValue("id")
	uc, err := a.store.SetUseCaseRequirements(r.Context(), u, pocID, r.PathValue("ucID"), req.RequirementIDs)
	if err != nil {
		writeStoreErr(w, err, "could not update use case requirements")
		return
	}
	a.audit(r.Context(), store.AuditEntry{
		ActorID: u.ID, ActorEmail: u.Email, POCID: pocID, Action: "usecase.link",
		EntityType: "use_case", EntityID: uc.ID,
		Detail: map[string]any{"requirements": len(uc.RequirementIDs)}, IP: a.clientIP(r),
	})
	writeJSON(w, http.StatusOK, publicUseCase(uc))
}

func (a *API) deleteUseCase(w http.ResponseWriter, r *http.Request) {
	a.deleteThing(w, r, "usecase", r.PathValue("ucID"), a.store.DeleteUseCase)
}

// ---------------------------------------------------------------- shared

type deleteFn func(ctx context.Context, u store.User, pocID, id string) error

func (a *API) deleteThing(w http.ResponseWriter, r *http.Request, kind, id string, del deleteFn) {
	u, _ := userFrom(r.Context())
	pocID := r.PathValue("id")
	if err := del(r.Context(), u, pocID, id); err != nil {
		writeStoreErr(w, err, "could not delete "+kind)
		return
	}
	a.audit(r.Context(), store.AuditEntry{
		ActorID: u.ID, ActorEmail: u.Email, POCID: pocID, Action: kind + ".delete",
		EntityType: kind, EntityID: id, IP: a.clientIP(r),
	})
	w.WriteHeader(http.StatusNoContent)
}

// requirementHistory serves one requirement's audit trail -- staff only.
func (a *API) requirementHistory(w http.ResponseWriter, r *http.Request) {
	u, _ := userFrom(r.Context())
	events, err := a.store.RequirementHistory(r.Context(), u, r.PathValue("id"), r.PathValue("reqID"))
	if err != nil {
		writeStoreErr(w, err, "could not load history")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"events": events})
}
