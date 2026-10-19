// Command attendance applies a reviewed attendance plan to one engagement's
// meetings: it adds the plan's new people to the stakeholder roster, then
// records who attended each meeting. Everything goes through internal/store
// acting as a named user, so the roster's scoping, the attendee snapshots,
// and the edit permissions are the app's own, not reimplemented here.
//
// Dry-run by default; --apply writes. Existing attendees on a meeting are
// kept: the plan only ever adds.
//
//	attendance -poc <id> -as <email> -plan plan.json [-apply]
//
// DATABASE_URL comes from the environment (CONSTRAINTS.md rule 1).
package main

import (
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"os"
	"strings"

	"github.com/bandarr-io/poc-toolset/internal/db"
	"github.com/bandarr-io/poc-toolset/internal/store"
)

type plan struct {
	NewStakeholders []struct {
		Key   string `json:"key"`
		Name  string `json:"name"`
		Email string `json:"email"`
		Role  string `json:"role"`
		Side  string `json:"side"`
	} `json:"new_stakeholders"`
	Meetings []struct {
		MeetingID string `json:"meeting_id"`
		Title     string `json:"title"`
		Date      string `json:"date"`
		Attendees []struct {
			StakeholderID *string `json:"stakeholder_id"`
			NewKey        *string `json:"new_key"`
			Name          string  `json:"name"`
		} `json:"attendees"`
	} `json:"meetings"`
}

func main() {
	pocID := flag.String("poc", "", "engagement id")
	as := flag.String("as", "", "email of the user to act as")
	planPath := flag.String("plan", "", "plan JSON file")
	apply := flag.Bool("apply", false, "write the changes (default is a dry run)")
	flag.Parse()
	if *pocID == "" || *as == "" || *planPath == "" {
		flag.Usage()
		os.Exit(2)
	}
	if err := run(*pocID, *as, *planPath, *apply); err != nil {
		fmt.Fprintln(os.Stderr, "attendance:", err)
		os.Exit(1)
	}
}

func run(pocID, as, planPath string, apply bool) error {
	raw, err := os.ReadFile(planPath)
	if err != nil {
		return err
	}
	var p plan
	if err := json.Unmarshal(raw, &p); err != nil {
		return fmt.Errorf("plan: %w", err)
	}

	ctx := context.Background()
	pool, err := db.Open(ctx, os.Getenv("DATABASE_URL"))
	if err != nil {
		return err
	}
	defer pool.Close()
	st := store.New(pool)
	u, _, err := st.GetUserByEmail(ctx, as)
	if err != nil {
		return fmt.Errorf("user %s: %w", as, err)
	}
	poc, err := st.GetPOC(ctx, u, pocID)
	if err != nil {
		return fmt.Errorf("engagement: %w", err)
	}
	mode := "DRY RUN"
	if apply {
		mode = "APPLY"
	}
	fmt.Printf("%s: %q as %s\n\n", mode, poc.CustomerName, u.Email)

	// New people first, so meetings can link them. A "new" person who is
	// already on the roster (same email, or same name when there is no email)
	// is linked, not duplicated.
	roster, err := st.ListStakeholders(ctx, u, pocID)
	if err != nil {
		return err
	}
	byEmail, byName := map[string]string{}, map[string]string{}
	for _, s := range roster {
		if s.Email != "" {
			byEmail[strings.ToLower(s.Email)] = s.ID
		}
		byName[strings.ToLower(s.Name)] = s.ID
	}
	newIDs := map[string]string{}
	created := 0
	fmt.Println("== new stakeholders")
	for _, n := range p.NewStakeholders {
		if id := byEmail[strings.ToLower(n.Email)]; n.Email != "" && id != "" {
			newIDs[n.Key] = id
			fmt.Printf("  = %s (%s) already on the roster by email\n", n.Name, n.Email)
			continue
		}
		if id := byName[strings.ToLower(n.Name)]; id != "" {
			newIDs[n.Key] = id
			fmt.Printf("  = %s already on the roster by name\n", n.Name)
			continue
		}
		fmt.Printf("  + %s, %s, %s, %s\n", n.Name, orDash(n.Email), orDash(n.Role), n.Side)
		created++
		if !apply {
			newIDs[n.Key] = "(new)" + n.Key
			continue
		}
		name, email, role, side := n.Name, n.Email, n.Role, n.Side
		s, err := st.CreateStakeholder(ctx, u, pocID, store.StakeholderInput{
			Name: &name, Email: &email, Role: &role, OrgSide: &side,
		})
		if err != nil {
			return fmt.Errorf("create stakeholder %s: %w", n.Name, err)
		}
		newIDs[n.Key] = s.ID
	}

	fmt.Println("\n== meetings")
	changed, added := 0, 0
	for _, m := range p.Meetings {
		mt, err := st.GetMeeting(ctx, u, pocID, m.MeetingID)
		if err != nil {
			return fmt.Errorf("meeting %s (%s): %w", m.Title, m.MeetingID, err)
		}
		// Keep whoever is already recorded; add the plan's people on top.
		keep := []store.Attendee{}
		have := map[string]bool{}
		for _, a := range mt.Attendees {
			if a.StakeholderID.Valid {
				have[a.StakeholderID.String] = true
				var k store.Attendee
				k.StakeholderID = a.StakeholderID
				keep = append(keep, k)
			} else {
				keep = append(keep, store.Attendee{Name: a.Name, Email: a.Email, Role: a.Role, OrgSide: a.OrgSide})
			}
		}
		var names []string
		for _, a := range m.Attendees {
			id := ""
			switch {
			case a.StakeholderID != nil && *a.StakeholderID != "":
				id = *a.StakeholderID
			case a.NewKey != nil:
				id = newIDs[*a.NewKey]
			}
			if id == "" {
				return fmt.Errorf("meeting %s: attendee %s has no stakeholder or known new key", m.Title, a.Name)
			}
			if have[id] {
				continue
			}
			have[id] = true
			names = append(names, a.Name)
			var k store.Attendee
			k.StakeholderID.String, k.StakeholderID.Valid = id, true
			keep = append(keep, k)
		}
		if len(names) == 0 {
			continue
		}
		changed++
		added += len(names)
		fmt.Printf("  %s  %s\n      + %s\n", m.Date, mt.Title, strings.Join(names, ", "))
		if apply {
			if _, err := st.SetAttendees(ctx, u, pocID, m.MeetingID, keep); err != nil {
				return fmt.Errorf("meeting %s: %w", m.Title, err)
			}
		}
	}

	fmt.Printf("\n%d new stakeholders, %d meetings gain %d attendees.\n", created, changed, added)
	if !apply {
		fmt.Println("DRY RUN: nothing written. Re-run with -apply.")
		return nil
	}
	return st.Audit(ctx, store.AuditEntry{
		ActorID: u.ID, ActorEmail: u.Email, POCID: pocID, Action: "attendance.import",
		EntityType: "poc", EntityID: pocID,
		Detail: map[string]any{
			"new_stakeholders": created, "meetings": changed, "attendees_added": added,
			"via": "tools/attendance from a reviewed calendar and transcript plan",
		},
	})
}

func orDash(s string) string {
	if s == "" {
		return "-"
	}
	return s
}
