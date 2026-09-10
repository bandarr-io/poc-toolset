package httpapi

import (
	"net/http"

	"github.com/bandarr-io/poc-toolset/internal/store"
)

func publicSeries(s store.MeetingSeries) map[string]any {
	out := map[string]any{
		"id": s.ID, "title": s.Title, "kind": s.Kind, "internal_only": s.InternalOnly,
		"location": s.Location, "duration_mins": s.DurationMins,
		"frequency": s.Frequency, "step": s.Step, "weekdays": orEmptyInts(s.Weekdays),
		"starts_on":   s.StartsOn.Format("2006-01-02"),
		"ends_on":     s.EndsOn.Format("2006-01-02"),
		"time_of_day": s.TimeOfDay, "timezone": s.Timezone,
		"occurrences": s.Occurrences,
	}
	if s.NextAt.Valid {
		out["next_at"] = s.NextAt.Time
	} else {
		out["next_at"] = nil
	}
	return out
}

func orEmptyInts(v []int) []int {
	if v == nil {
		return []int{}
	}
	return v
}

// seriesReq is the whole pattern every time. A series has no partial update:
// the occurrences are generated from the rule as a unit, so patching one field
// would still mean rebuilding the future from all of them.
type seriesReq struct {
	Title        string `json:"title"`
	Kind         string `json:"kind"`
	InternalOnly bool   `json:"internal_only"`
	Location     string `json:"location"`
	DurationMins int    `json:"duration_mins"`
	Frequency    string `json:"frequency"`
	Step         int    `json:"step"`
	Weekdays     []int  `json:"weekdays"`
	StartsOn     string `json:"starts_on"`
	EndsOn       string `json:"ends_on"`
	TimeOfDay    string `json:"time_of_day"`
	Timezone     string `json:"timezone"`
}

func (r seriesReq) input() store.MeetingSeriesInput {
	return store.MeetingSeriesInput{
		Title: r.Title, Kind: r.Kind, InternalOnly: r.InternalOnly,
		Location: r.Location, DurationMins: r.DurationMins,
		Frequency: r.Frequency, Step: r.Step, Weekdays: r.Weekdays,
		StartsOn: r.StartsOn, EndsOn: r.EndsOn,
		TimeOfDay: r.TimeOfDay, Timezone: r.Timezone,
	}
}

func (a *API) listMeetingSeries(w http.ResponseWriter, r *http.Request) {
	u, _ := userFrom(r.Context())
	list, err := a.store.ListMeetingSeries(r.Context(), u, r.PathValue("id"))
	if err != nil {
		writeStoreErr(w, err, "could not list meeting series")
		return
	}
	out := make([]map[string]any, 0, len(list))
	for _, s := range list {
		out = append(out, publicSeries(s))
	}
	writeJSON(w, http.StatusOK, map[string]any{"series": out})
}

func (a *API) createMeetingSeries(w http.ResponseWriter, r *http.Request) {
	u, _ := userFrom(r.Context())
	var req seriesReq
	if err := decode(r, &req); err != nil {
		writeErr(w, http.StatusBadRequest, errBadInput.Error())
		return
	}
	pocID := r.PathValue("id")
	s, err := a.store.CreateMeetingSeries(r.Context(), u, pocID, req.input())
	if err != nil {
		writeStoreErr(w, err, "could not create the series")
		return
	}
	a.audit(r.Context(), store.AuditEntry{
		ActorID: u.ID, ActorEmail: u.Email, POCID: pocID, Action: "meeting_series.create",
		EntityType: "meeting_series", EntityID: s.ID,
		Detail: map[string]any{"title": s.Title, "occurrences": s.Occurrences}, IP: a.clientIP(r),
	})
	writeJSON(w, http.StatusCreated, publicSeries(s))
}

func (a *API) putMeetingSeries(w http.ResponseWriter, r *http.Request) {
	u, _ := userFrom(r.Context())
	var req seriesReq
	if err := decode(r, &req); err != nil {
		writeErr(w, http.StatusBadRequest, errBadInput.Error())
		return
	}
	pocID, seriesID := r.PathValue("id"), r.PathValue("seriesID")
	s, err := a.store.UpdateMeetingSeries(r.Context(), u, pocID, seriesID, req.input())
	if err != nil {
		writeStoreErr(w, err, "could not update the series")
		return
	}
	a.audit(r.Context(), store.AuditEntry{
		ActorID: u.ID, ActorEmail: u.Email, POCID: pocID, Action: "meeting_series.update",
		EntityType: "meeting_series", EntityID: s.ID,
		Detail: map[string]any{"title": s.Title, "occurrences": s.Occurrences}, IP: a.clientIP(r),
	})
	writeJSON(w, http.StatusOK, publicSeries(s))
}

func (a *API) deleteMeetingSeries(w http.ResponseWriter, r *http.Request) {
	u, _ := userFrom(r.Context())
	pocID, seriesID := r.PathValue("id"), r.PathValue("seriesID")
	if err := a.store.DeleteMeetingSeries(r.Context(), u, pocID, seriesID); err != nil {
		writeStoreErr(w, err, "could not delete the series")
		return
	}
	a.audit(r.Context(), store.AuditEntry{
		ActorID: u.ID, ActorEmail: u.Email, POCID: pocID, Action: "meeting_series.delete",
		EntityType: "meeting_series", EntityID: seriesID, IP: a.clientIP(r),
	})
	w.WriteHeader(http.StatusNoContent)
}
