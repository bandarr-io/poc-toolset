package httpapi

import (
	"net/http"
	"strings"

	"github.com/bandarr-io/poc-toolset/internal/store"
)

func publicCatalogEntry(c store.CatalogEntry) map[string]any {
	return map[string]any{
		"id": c.ID, "kind": c.Kind, "title": c.Title,
		"description": c.Description, "demo_plan": c.DemoPlan,
		"fit": c.Fit, "section_hint": c.SectionHint,
		"added_by_name": c.AddedByName, "times_used": c.TimesUsed,
		"created_at": c.CreatedAt,
	}
}

// ---------------------------------------------------------------- clone

func (a *API) clonePOC(w http.ResponseWriter, r *http.Request) {
	u, _ := userFrom(r.Context())
	var req struct {
		CustomerName string `json:"customer_name"`
		Slug         string `json:"slug"`
	}
	if err := decode(r, &req); err != nil {
		writeErr(w, http.StatusBadRequest, errBadInput.Error())
		return
	}
	sourceID := r.PathValue("id")
	p, err := a.store.ClonePOC(r.Context(), u, sourceID, req.CustomerName, req.Slug)
	if err != nil {
		writeStoreErr(w, err, "could not clone engagement")
		return
	}
	a.audit(r.Context(), store.AuditEntry{
		ActorID: u.ID, ActorEmail: u.Email, POCID: p.ID, Action: "poc.clone",
		EntityType: "poc", EntityID: p.ID,
		Detail: map[string]any{"source_poc_id": sourceID}, IP: a.clientIP(r),
	})
	writeJSON(w, http.StatusCreated, publicPOC(p))
}

// ---------------------------------------------------------------- templates

func (a *API) listTemplates(w http.ResponseWriter, r *http.Request) {
	u, _ := userFrom(r.Context())
	ts, err := a.store.ListTemplates(r.Context(), u)
	if err != nil {
		writeStoreErr(w, err, "could not list templates")
		return
	}
	out := make([]map[string]any, 0, len(ts))
	for _, t := range ts {
		m := publicPOC(t.POC)
		m["sections"] = t.Sections
		m["requirements"] = t.Requirements
		m["use_cases"] = t.UseCases
		out = append(out, m)
	}
	writeJSON(w, http.StatusOK, out)
}

func (a *API) createTemplate(w http.ResponseWriter, r *http.Request) {
	u, _ := userFrom(r.Context())
	var req struct {
		Name string `json:"name"`
		Slug string `json:"slug"`
	}
	if err := decode(r, &req); err != nil || strings.TrimSpace(req.Name) == "" || strings.TrimSpace(req.Slug) == "" {
		writeErr(w, http.StatusBadRequest, "name and slug are required")
		return
	}
	p, err := a.store.CreateTemplate(r.Context(), u, req.Name, req.Slug)
	if err != nil {
		writeStoreErr(w, err, "could not create template")
		return
	}
	a.audit(r.Context(), store.AuditEntry{
		ActorID: u.ID, ActorEmail: u.Email, POCID: p.ID, Action: "template.create",
		EntityType: "poc", EntityID: p.ID, IP: a.clientIP(r),
	})
	writeJSON(w, http.StatusCreated, publicPOC(p))
}

func (a *API) saveAsTemplate(w http.ResponseWriter, r *http.Request) {
	u, _ := userFrom(r.Context())
	var req struct {
		Name string `json:"name"`
		Slug string `json:"slug"`
	}
	if err := decode(r, &req); err != nil {
		writeErr(w, http.StatusBadRequest, errBadInput.Error())
		return
	}
	sourceID := r.PathValue("id")
	p, err := a.store.SaveAsTemplate(r.Context(), u, sourceID, req.Name, req.Slug)
	if err != nil {
		writeStoreErr(w, err, "could not save as template")
		return
	}
	a.audit(r.Context(), store.AuditEntry{
		ActorID: u.ID, ActorEmail: u.Email, POCID: p.ID, Action: "template.save_from",
		EntityType: "poc", EntityID: p.ID,
		Detail: map[string]any{"source_poc_id": sourceID}, IP: a.clientIP(r),
	})
	writeJSON(w, http.StatusCreated, publicPOC(p))
}

// ---------------------------------------------------------------- catalog

func (a *API) listCatalog(w http.ResponseWriter, r *http.Request) {
	u, _ := userFrom(r.Context())
	entries, err := a.store.ListCatalog(r.Context(), u, r.URL.Query().Get("kind"))
	if err != nil {
		writeStoreErr(w, err, "could not list the catalog")
		return
	}
	out := make([]map[string]any, 0, len(entries))
	for _, c := range entries {
		out = append(out, publicCatalogEntry(c))
	}
	writeJSON(w, http.StatusOK, map[string]any{"entries": out})
}

func (a *API) addToCatalog(w http.ResponseWriter, r *http.Request) {
	u, _ := userFrom(r.Context())
	var req struct {
		Kind          string `json:"kind"`
		RequirementID string `json:"requirement_id"`
		UseCaseID     string `json:"use_case_id"`
		QuestionID    string `json:"question_id"`
	}
	if err := decode(r, &req); err != nil {
		writeErr(w, http.StatusBadRequest, errBadInput.Error())
		return
	}
	pocID := r.PathValue("id")

	var (
		c   store.CatalogEntry
		err error
	)
	switch req.Kind {
	case "use_case":
		c, err = a.store.AddUseCaseToCatalog(r.Context(), u, pocID, req.UseCaseID)
	case "question":
		c, err = a.store.AddQuestionToCatalog(r.Context(), u, pocID, req.QuestionID)
	case "requirement", "":
		c, err = a.store.AddRequirementToCatalog(r.Context(), u, pocID, req.RequirementID)
	default:
		writeErr(w, http.StatusBadRequest, "kind must be requirement, use_case, or question")
		return
	}
	if err != nil {
		writeStoreErr(w, err, "could not add to the catalog")
		return
	}
	a.audit(r.Context(), store.AuditEntry{
		ActorID: u.ID, ActorEmail: u.Email, POCID: pocID, Action: "catalog.add",
		EntityType: "catalog_entry", EntityID: c.ID,
		Detail: map[string]any{"kind": c.Kind, "title": c.Title}, IP: a.clientIP(r),
	})
	writeJSON(w, http.StatusCreated, publicCatalogEntry(c))
}

func (a *API) insertFromCatalog(w http.ResponseWriter, r *http.Request) {
	u, _ := userFrom(r.Context())
	var req struct {
		EntryID   string `json:"entry_id"`
		SectionID string `json:"section_id"`
	}
	if err := decode(r, &req); err != nil {
		writeErr(w, http.StatusBadRequest, errBadInput.Error())
		return
	}
	pocID := r.PathValue("id")
	if err := a.store.InsertFromCatalog(r.Context(), u, pocID, req.EntryID, req.SectionID); err != nil {
		writeStoreErr(w, err, "could not insert from the catalog")
		return
	}
	a.audit(r.Context(), store.AuditEntry{
		ActorID: u.ID, ActorEmail: u.Email, POCID: pocID, Action: "catalog.insert",
		EntityType: "catalog_entry", EntityID: req.EntryID, IP: a.clientIP(r),
	})
	w.WriteHeader(http.StatusNoContent)
}

func (a *API) deleteCatalogEntry(w http.ResponseWriter, r *http.Request) {
	u, _ := userFrom(r.Context())
	id := r.PathValue("entryID")
	if err := a.store.DeleteCatalogEntry(r.Context(), u, id); err != nil {
		writeStoreErr(w, err, "could not delete the catalog entry")
		return
	}
	a.audit(r.Context(), store.AuditEntry{
		ActorID: u.ID, ActorEmail: u.Email, Action: "catalog.delete",
		EntityType: "catalog_entry", EntityID: id, IP: a.clientIP(r),
	})
	w.WriteHeader(http.StatusNoContent)
}
