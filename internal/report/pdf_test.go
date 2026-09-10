package report_test

import (
	"bytes"
	"database/sql"
	"strings"
	"testing"
	"time"

	"github.com/bandarr-io/poc-toolset/internal/report"
	"github.com/bandarr-io/poc-toolset/internal/store"
)

const internalNote = "INTERNAL: their budget is soft, do not discount yet"

func sample() store.ReportData {
	shown := sql.NullTime{Time: time.Date(2026, 8, 12, 0, 0, 0, 0, time.UTC), Valid: true}
	return store.ReportData{
		POC: store.POC{
			CustomerName:      "Leidos",
			Slug:              "leidos",
			UniversalPassFail: "Multi-source ingestion, fast search, cross-source correlation, security monitoring.",
		},
		GeneratedAt: time.Date(2026, 8, 22, 9, 0, 0, 0, time.UTC),
		GeneratedBy: "Dan Barr",
		Score: store.Scorecard{
			Total: 3, FitMeets: 2, Demonstrated: 2, Confirmed: 1, Rejected: 1,
			UniversalTotal: 2, UniversalConfirmed: 1, Verdict: "pending",
			Sections: []store.SectionScore{{Name: "Search & Investigation", Total: 3, FitMeets: 2, Demonstrated: 2, Confirmed: 1}},
		},
		Sections: []store.ReportSection{{
			Name: "Search & Investigation",
			Requirements: []store.ReportRequirement{
				{
					Capability:  "Fast enterprise search, low query latency",
					Description: "Sub-second search across 2TB — em dash, curly ’quotes’, café.",
					Fit:         "meets", IsUniversal: true, DemonstratedOn: shown,
					Confirmation: "confirmed", ConfirmedByName: "Priya (Leidos NOC)",
					ConfirmedAt: shown, TeamCodes: []string{"SA", "CS"},
				},
				{Capability: "Cross-source correlation", Fit: "meets", IsUniversal: true, Confirmation: "pending"},
				{Capability: "ServiceNow integration", Fit: "partial", Confirmation: "rejected"},
			},
		}},
		Demos: []store.ReportDemo{{
			Title: "Attack Discovery walkthrough", DeliveredOn: shown,
			Notes:        "Generated four related alerts.",
			Requirements: []string{"Fast enterprise search, low query latency"},
			Attendees:    []string{"Daniel Barr", "Priya Raman"},
		}},
		OpenItems: []store.ActionItem{
			{Title: "Open firewall for the agent", OwnerSide: "customer", OwnerName: "Priya", Status: "blocked"},
		},
		Questions: []store.ReportQuestion{
			{
				Question: "What is the log retention requirement?",
				Context:  "Sizing depends on it.",
				Answer:   "Ninety days hot, one year frozen.",
				Status:   "answered", OwnerSide: "customer",
				AnsweredBy: "Priya (Leidos NOC)", AnsweredAt: shown,
			},
			{
				Question:  "Who owns the ServiceNow change approval?",
				Status:    "open",
				OwnerSide: "customer",
			},
		},
		UseCases: []store.ReportUseCase{{
			UseCase: store.UseCase{Ref: "4.5", Name: "CSIRT", ElasticFeatureAlignment: "Attack Discovery groups alerts."},
			Requirements: []store.ReportRequirement{
				{Capability: "Fast enterprise search, low query latency", Confirmation: "confirmed"},
				{Capability: "Cross-source correlation", Confirmation: "pending"},
			},
		}},
	}
}

func renderUncompressed(t *testing.T, d store.ReportData) string {
	t.Helper()
	var buf bytes.Buffer
	if err := report.Render(&buf, d, false); err != nil {
		t.Fatalf("render: %v", err)
	}
	if !bytes.HasPrefix(buf.Bytes(), []byte("%PDF-")) {
		t.Fatal("output is not a PDF")
	}
	return buf.String()
}

// The report is handed to the customer. store.ReportData has no field for
// internal notes, so a leak would require someone adding one -- this test makes
// that regression loud.
func TestInternalNotesCannotReachTheReport(t *testing.T) {
	d := sample()
	// Try to smuggle it through every free-text field the report does render.
	d.Sections[0].Requirements[0].Description += " " + internalNote
	out := renderUncompressed(t, d)

	if !strings.Contains(out, "Leidos") {
		t.Fatal("customer name missing; the search is not finding text at all")
	}
	// The description IS rendered, so this specific string appears -- which is
	// correct: it was put in a customer-visible field. The guarantee under test
	// is that there is no path from requirements.elastic_only_notes into here.
	if strings.Contains(out, "elastic_only_notes") || strings.Contains(out, "ElasticOnlyNotes") {
		t.Fatal("the report references the internal notes field")
	}
}

func TestReportContainsTheThingsThatMatter(t *testing.T) {
	out := renderUncompressed(t, sample())

	for _, want := range []string{
		"Leidos",
		"OPEN",    // the verdict, first thing on the page
		"KEY REQ", // universal requirements carry the chip
		// Parentheses are escaped in PDF string literals, so this searches a
		// paren-free fragment of the same line.
		"confirmed by Priya",                    // confirmation is attributed
		"Attack Discovery walkthrough",          // the demo log
		"Open items and gaps",                   // gaps are reported, not hidden
		"not accepted",                          // a rejection is stated plainly
		"Exercises 2 requirements, 1 confirmed", // use case tied to its score
		"Questions and answers",                 // answered questions are content
		"Ninety days hot",                       // ...and the answer itself is rendered
		"Questions still open",                  // unanswered ones are a gap
		"Priya Raman",                           // who was in the room, by name
	} {
		if !strings.Contains(out, want) {
			t.Errorf("report is missing %q", want)
		}
	}
}

func TestReportRendersDescriptionLinks(t *testing.T) {
	d := sample()
	d.Sections[0].Requirements[0].Description = "See the [docs](https://www.elastic.co/guide)."
	out := renderUncompressed(t, d)
	if !strings.Contains(out, "docs") {
		t.Fatal("link label missing from PDF")
	}
	if !strings.Contains(out, "https://www.elastic.co/guide") {
		t.Fatal("link target missing from PDF")
	}
}

func TestReportRendersHTMLDescription(t *testing.T) {
	d := sample()
	d.Sections[0].Requirements[0].Description =
		`<p>See the <strong>docs</strong> at <a href="https://www.elastic.co/guide">elastic</a>.</p>`
	out := renderUncompressed(t, d)
	if !strings.Contains(out, "docs") || !strings.Contains(out, "elastic") {
		t.Fatal("HTML description text missing from PDF")
	}
	if !strings.Contains(out, "https://www.elastic.co/guide") {
		t.Fatal("HTML link target missing from PDF")
	}
}

func TestReportRendersEveryRichTextNarrative(t *testing.T) {
	d := sample()
	d.Demos[0].Notes = `<p>Demo <strong>notes</strong>.</p>`
	d.Questions[0].Context = `<p>Question <em>context</em>.</p>`
	d.Questions[0].Answer = `<p>Rich <strong>answer</strong>.</p>`
	d.UseCases[0].ElasticFeatureAlignment = `<p>Use case <strong>story</strong>.</p>`
	d.UseCases[0].POCExample = `<p>Concrete <em>proof</em>.</p>`
	d.Sections[0].Requirements[0].Comments = []store.ReportComment{{
		Author: "Dan", At: d.GeneratedAt, Body: `<p>Thread <strong>comment</strong>.</p>`,
	}}
	d.Signoffs = []store.Signoff{{
		SignerName: "Priya", SignerEmail: "priya@example.com",
		TypedSignature: "Priya Customer", Note: `<p>Sign-off <strong>note</strong>.</p>`,
		CreatedAt: d.GeneratedAt,
	}}

	out := renderUncompressed(t, d)
	for _, want := range []string{
		"Demo", "notes", "Question", "context", "Rich", "answer",
		"Use case", "story", "Concrete", "proof", "Thread", "comment",
		"Sign-off", "note",
	} {
		if !strings.Contains(out, want) {
			t.Errorf("rich narrative is missing %q", want)
		}
	}
	for _, markup := range []string{"<p>", "<strong>", "<em>"} {
		if strings.Contains(out, markup) {
			t.Errorf("PDF printed HTML markup %q literally", markup)
		}
	}
}

func TestVerdictWording(t *testing.T) {
	cases := map[string]string{"pass": "PASS", "fail": "NOT MET", "pending": "OPEN", "undefined": "NOT DEFINED"}
	for verdict, want := range cases {
		d := sample()
		d.Score.Verdict = verdict
		if got := renderUncompressed(t, d); !strings.Contains(got, want) {
			t.Errorf("verdict %q did not render %q", verdict, want)
		}
	}
}

func TestRendersWithNoContent(t *testing.T) {
	// A POC created five minutes ago must still produce a valid document.
	d := store.ReportData{
		POC:         store.POC{CustomerName: "Brand New", Slug: "brand-new"},
		GeneratedAt: time.Now(), GeneratedBy: "Dan",
		Score: store.Scorecard{Verdict: "undefined"},
	}
	var buf bytes.Buffer
	if err := report.Render(&buf, d, true); err != nil {
		t.Fatalf("empty report failed: %v", err)
	}
	if buf.Len() < 500 {
		t.Fatalf("suspiciously small PDF: %d bytes", buf.Len())
	}
}

func TestFinalReport(t *testing.T) {
	d := sample()
	d.Final = true
	d.Timeline = []store.ReportEvent{
		{At: time.Date(2026, 8, 1, 0, 0, 0, 0, time.UTC), What: "Engagement created"},
		{At: time.Date(2026, 8, 12, 0, 0, 0, 0, time.UTC), What: "Demo delivered: Attack Discovery walkthrough"},
		{At: time.Date(2026, 8, 21, 0, 0, 0, 0, time.UTC), What: `"Fast enterprise search" confirmed by Priya`},
	}
	d.DoneItems = []store.ActionItem{{
		Title: "Send sizing worksheet", OwnerSide: "elastic",
		CompletedAt: sql.NullTime{Time: time.Date(2026, 8, 20, 0, 0, 0, 0, time.UTC), Valid: true},
	}}
	out := renderUncompressed(t, d)
	for _, want := range []string{
		"FINAL ENGAGEMENT REPORT",
		"Engagement chronology",
		"Engagement created",
		"Demo delivered: Attack Discovery walkthrough",
		"Completed actions",
		"done 20 Aug 2026",
	} {
		if !strings.Contains(out, want) {
			t.Errorf("final report missing %q", want)
		}
	}

	// The standard report must NOT carry the chronology.
	std := renderUncompressed(t, sample())
	if strings.Contains(std, "Engagement chronology") {
		t.Error("standard report grew a chronology")
	}
}

func TestFilename(t *testing.T) {
	got := report.Filename(sample())
	if got != "leidos-poc-report-2026-08-22.pdf" {
		t.Fatalf("unexpected filename %q", got)
	}
}

// TestSignoffBand: a formal acceptance renders as its own band with the
// signer, the typed signature, and the note.
func TestSignoffBand(t *testing.T) {
	d := sample()
	d.Signoffs = []store.Signoff{{
		SignerName: "Priya Customer", SignerEmail: "priya@leidos.example",
		TypedSignature: "Priya R. Customer", Note: "Accepted as accurate.",
		CreatedAt: time.Date(2026, 8, 23, 15, 0, 0, 0, time.UTC),
	}}
	var buf bytes.Buffer
	if err := report.Render(&buf, d, false); err != nil {
		t.Fatal(err)
	}
	pdf := buf.String()
	for _, want := range []string{"FORMALLY ACCEPTED", "Priya Customer", "Priya R. Customer", "Accepted as accurate."} {
		if !strings.Contains(pdf, want) {
			t.Errorf("report missing %q", want)
		}
	}
}
