// Package report renders the customer-facing PDF handed over at POC close.
//
// It draws from store.ReportData, whose types have no field for Elastic-only
// notes. That is deliberate: there is nothing here to forget to strip.
package report

import (
	"fmt"
	"io"
	"strings"

	"github.com/bandarr-io/poc-toolset/internal/store"
	"github.com/go-pdf/fpdf"
)

const (
	pageW   = 210.0 // A4 width in mm
	marginL = 15.0
	marginR = 15.0
	bodyW   = pageW - marginL - marginR
)

// Colours are muted greys with one accent, so the document prints legibly in
// black and white -- these get printed and put in binders.
var (
	ink      = [3]int{25, 30, 38}
	inkSoft  = [3]int{110, 120, 132}
	rule     = [3]int{215, 220, 226}
	bandFill = [3]int{243, 245, 248}
	green    = [3]int{16, 110, 72}
	amber    = [3]int{150, 100, 0}
	red      = [3]int{164, 38, 30}
)

type doc struct {
	pdf *fpdf.Fpdf
	tr  func(string) string
	d   store.ReportData
}

// Render writes the report to w. Compress=false is used by tests so the text can
// be searched in the raw bytes.
func Render(w io.Writer, data store.ReportData, compress bool) error {
	pdf := fpdf.New("P", "mm", "A4", "")
	pdf.SetCompression(compress)
	pdf.SetMargins(marginL, 18, marginR)
	pdf.SetAutoPageBreak(true, 20)
	pdf.SetTitle(fmt.Sprintf("%s — Elastic POC report", data.POC.CustomerName), true)
	pdf.SetCreator("Elastic POC Toolset", true)

	dc := &doc{pdf: pdf, tr: pdf.UnicodeTranslatorFromDescriptor("cp1252"), d: data}
	dc.footer()

	pdf.AddPage()
	dc.cover()
	dc.verdict()
	dc.summary()

	dc.sectionScores()
	dc.requirements()
	dc.demoLog()
	dc.openItems()
	dc.useCases()

	if err := pdf.Error(); err != nil {
		return fmt.Errorf("render pdf: %w", err)
	}
	return pdf.Output(w)
}

// Filename is a safe, descriptive download name.
func Filename(d store.ReportData) string {
	slug := d.POC.Slug
	if slug == "" {
		slug = "poc"
	}
	return fmt.Sprintf("%s-poc-report-%s.pdf", slug, d.GeneratedAt.Format("2006-01-02"))
}

func (c *doc) footer() {
	c.pdf.SetFooterFunc(func() {
		c.pdf.SetY(-15)
		c.pdf.SetFont("Helvetica", "", 8)
		c.setText(inkSoft)
		c.pdf.CellFormat(bodyW/2, 6, c.tr(c.d.POC.CustomerName+" — Elastic POC report"), "", 0, "L", false, 0, "")
		c.pdf.CellFormat(bodyW/2, 6, fmt.Sprintf("Page %d", c.pdf.PageNo()), "", 0, "R", false, 0, "")
	})
}

func (c *doc) cover() {
	p := c.pdf
	p.SetFont("Helvetica", "", 10)
	c.setText(inkSoft)
	p.CellFormat(0, 6, c.tr("Proof of Concept — outcome report"), "", 1, "L", false, 0, "")

	p.SetFont("Helvetica", "B", 24)
	c.setText(ink)
	p.CellFormat(0, 13, c.tr(c.d.POC.CustomerName), "", 1, "L", false, 0, "")

	p.SetFont("Helvetica", "", 9)
	c.setText(inkSoft)
	line := fmt.Sprintf("Generated %s by %s",
		c.d.GeneratedAt.Format("2 January 2006"), c.d.GeneratedBy)
	p.CellFormat(0, 5, c.tr(line), "", 1, "L", false, 0, "")
	p.Ln(4)
}

// verdict is the first thing the reader sees, because it is the only thing some
// readers will read.
func (c *doc) verdict() {
	p := c.pdf
	u := c.d.Score

	var label, body string
	var colour [3]int
	switch u.Verdict {
	case "pass":
		label, colour = "PASS", green
		body = fmt.Sprintf("All %d requirements agreed to decide this evaluation were confirmed by %s.",
			u.UniversalTotal, c.d.POC.CustomerName)
	case "fail":
		label, colour = "NOT MET", red
		body = "At least one requirement agreed to decide this evaluation was not accepted."
	case "pending":
		label, colour = "OPEN", amber
		body = fmt.Sprintf("%d of %d deciding requirements confirmed. The evaluation is not yet settled.",
			u.UniversalConfirmed, u.UniversalTotal)
	default:
		label, colour = "NOT DEFINED", inkSoft
		body = "No requirements were marked as deciding the outcome of this evaluation."
	}

	y := p.GetY()
	p.SetFillColor(bandFill[0], bandFill[1], bandFill[2])
	p.SetDrawColor(rule[0], rule[1], rule[2])
	p.Rect(marginL, y, bodyW, 18, "FD")

	p.SetXY(marginL+5, y+3)
	p.SetFont("Helvetica", "B", 14)
	c.setText(colour)
	p.CellFormat(45, 7, c.tr(label), "", 0, "L", false, 0, "")

	p.SetXY(marginL+50, y+4)
	p.SetFont("Helvetica", "", 9.5)
	c.setText(ink)
	p.MultiCell(bodyW-55, 4.6, c.tr(body), "", "L", false)

	p.SetY(y + 24)

	if c.d.POC.UniversalPassFail != "" {
		p.SetFont("Helvetica", "I", 8.5)
		c.setText(inkSoft)
		p.MultiCell(bodyW, 4.2, c.tr("Agreed basis: "+c.d.POC.UniversalPassFail), "", "L", false)
		p.Ln(2)
	}
}

func (c *doc) summary() {
	t := c.d.Score
	c.h2("Summary")

	stats := [][2]string{
		{"Requirements evaluated", fmt.Sprint(t.Total)},
		{"Elastic meets the requirement", fmt.Sprintf("%d of %d", t.FitMeets, t.Total)},
		{"Demonstrated during the POC", fmt.Sprintf("%d of %d", t.Demonstrated, t.Total)},
		{"Confirmed by the customer", fmt.Sprintf("%d of %d", t.Confirmed, t.Total)},
	}
	if t.Rejected > 0 {
		stats = append(stats, [2]string{"Not accepted", fmt.Sprint(t.Rejected)})
	}

	p := c.pdf
	p.SetFont("Helvetica", "", 10)
	for _, s := range stats {
		c.setText(inkSoft)
		p.CellFormat(90, 6.5, c.tr(s[0]), "", 0, "L", false, 0, "")
		p.SetFont("Helvetica", "B", 10)
		c.setText(ink)
		p.CellFormat(0, 6.5, c.tr(s[1]), "", 1, "L", false, 0, "")
		p.SetFont("Helvetica", "", 10)
	}
	p.Ln(3)
}

func (c *doc) sectionScores() {
	if len(c.d.Sections) == 0 {
		return
	}
	c.h2("Results by capability area")
	widths := []float64{86, 22, 24, 24, 24}
	c.tableHead([]string{"Capability area", "Total", "Meets", "Shown", "Confirmed"}, widths)

	p := c.pdf
	p.SetFont("Helvetica", "", 9)
	for _, s := range c.d.Sections {
		c.rowGuard(7)
		c.setText(ink)
		p.CellFormat(widths[0], 7, c.tr(clip(s.Name, 52)), "B", 0, "L", false, 0, "")
		for i, v := range []int{s.Score.Total, s.Score.FitMeets, s.Score.Demonstrated, s.Score.Confirmed} {
			p.CellFormat(widths[i+1], 7, fmt.Sprint(v), "B", 0, "C", false, 0, "")
		}
		p.Ln(-1)
	}
	p.Ln(4)
}

func (c *doc) requirements() {
	if len(c.d.Sections) == 0 {
		return
	}
	c.blockStart(60)
	c.h2("Requirements in detail")

	p := c.pdf
	for _, sec := range c.d.Sections {
		// A section heading alone at the foot of a page is a widow. Reserve room
		// for the heading plus its first requirement.
		c.rowGuard(30)
		p.SetFont("Helvetica", "B", 10.5)
		c.setText(ink)
		p.SetFillColor(bandFill[0], bandFill[1], bandFill[2])
		p.CellFormat(bodyW, 7.5, c.tr("  "+sec.Name), "", 1, "L", true, 0, "")
		p.Ln(1.5)

		for _, r := range sec.Requirements {
			c.requirementRow(r)
		}
		p.Ln(3)
	}
}

func (c *doc) requirementRow(r store.ReportRequirement) {
	p := c.pdf
	c.rowGuard(16)

	p.SetFont("Helvetica", "B", 9.5)
	c.setText(ink)
	title := r.Capability
	if r.IsUniversal {
		title += "  [decides outcome]"
	}
	p.MultiCell(bodyW, 4.8, c.tr(title), "", "L", false)

	if r.Description != "" {
		p.SetFont("Helvetica", "", 8.5)
		c.setText(inkSoft)
		p.MultiCell(bodyW, 4.1, c.tr(clip(r.Description, 600)), "", "L", false)
	}

	// Status line: the three states kept apart, in words rather than codes.
	p.SetFont("Helvetica", "", 8.5)
	parts := []string{"Elastic: " + fitWord(r.Fit)}
	if r.DemonstratedOn.Valid {
		parts = append(parts, "demonstrated "+r.DemonstratedOn.Time.Format("2 Jan 2006"))
	} else {
		parts = append(parts, "not demonstrated")
	}
	switch r.Confirmation {
	case "confirmed":
		s := "confirmed"
		if r.ConfirmedByName != "" {
			s += " by " + r.ConfirmedByName
		}
		if r.ConfirmedAt.Valid {
			s += " on " + r.ConfirmedAt.Time.Format("2 Jan 2006")
		}
		parts = append(parts, s)
		c.setText(green)
	case "rejected":
		parts = append(parts, "not accepted")
		c.setText(red)
	default:
		parts = append(parts, "awaiting confirmation")
		c.setText(amber)
	}
	if len(r.TeamCodes) > 0 {
		parts = append(parts, "teams: "+strings.Join(r.TeamCodes, ", "))
	}
	p.MultiCell(bodyW, 4.1, c.tr(strings.Join(parts, "  ·  ")), "", "L", false)

	if len(r.EvidenceFiles) > 0 {
		p.SetFont("Helvetica", "I", 8)
		c.setText(inkSoft)
		p.MultiCell(bodyW, 4.0, c.tr(fmt.Sprintf("Evidence on file (%d): %s",
			len(r.EvidenceFiles), clip(strings.Join(r.EvidenceFiles, ", "), 140))), "", "L", false)
	}
	if len(r.Comments) > 0 {
		p.SetFont("Helvetica", "", 8)
		c.setText(inkSoft)
		// The whole thread when short; the most recent five when not.
		start := 0
		if len(r.Comments) > 5 {
			start = len(r.Comments) - 5
			p.MultiCell(bodyW, 4.0, c.tr(fmt.Sprintf(
				"Discussion (%d comments, most recent shown):", len(r.Comments))), "", "L", false)
		}
		for _, cm := range r.Comments[start:] {
			c.rowGuard(5)
			line := fmt.Sprintf("   — %s, %s: %s",
				cm.Author, cm.At.Format("2 Jan"), clip(cm.Body, 180))
			p.MultiCell(bodyW, 4.0, c.tr(line), "", "L", false)
		}
	}

	p.SetDrawColor(rule[0], rule[1], rule[2])
	y := p.GetY() + 1.5
	p.Line(marginL, y, pageW-marginR, y)
	p.SetY(y + 2.5)
}

func (c *doc) demoLog() {
	if len(c.d.Demos) == 0 {
		return
	}
	c.blockStart(50)
	c.h2("What was demonstrated")

	p := c.pdf
	for _, d := range c.d.Demos {
		c.rowGuard(16)
		p.SetFont("Helvetica", "B", 9.5)
		c.setText(ink)
		when := "date not recorded"
		if d.DeliveredOn.Valid {
			when = d.DeliveredOn.Time.Format("2 January 2006")
		}
		p.MultiCell(bodyW, 4.8, c.tr(d.Title+"  —  "+when), "", "L", false)

		if d.Notes != "" {
			p.SetFont("Helvetica", "", 8.5)
			c.setText(inkSoft)
			p.MultiCell(bodyW, 4.1, c.tr(clip(d.Notes, 400)), "", "L", false)
		}
		p.SetFont("Helvetica", "", 8.5)
		c.setText(inkSoft)
		if len(d.Requirements) == 0 {
			p.MultiCell(bodyW, 4.1, c.tr("No requirements were linked to this session."), "", "L", false)
		} else {
			for _, cap := range d.Requirements {
				p.MultiCell(bodyW, 4.1, c.tr("   •  "+clip(cap, 110)), "", "L", false)
			}
		}
		if len(d.EvidenceFiles) > 0 {
			p.SetFont("Helvetica", "I", 8)
			p.MultiCell(bodyW, 4.0, c.tr(fmt.Sprintf("Evidence on file (%d): %s",
				len(d.EvidenceFiles), clip(strings.Join(d.EvidenceFiles, ", "), 140))), "", "L", false)
		}
		p.Ln(3)
	}
}

func (c *doc) openItems() {
	// Gaps go in the report. A POC report that lists only what went well is not
	// a record, it is a brochure.
	var unconfirmed []store.ReportRequirement
	for _, sec := range c.d.Sections {
		for _, r := range sec.Requirements {
			if r.Confirmation != "confirmed" {
				unconfirmed = append(unconfirmed, r)
			}
		}
	}
	if len(unconfirmed) == 0 && len(c.d.OpenItems) == 0 {
		return
	}

	c.blockStart(50)
	c.h2("Open items and gaps")
	p := c.pdf

	if len(unconfirmed) > 0 {
		p.SetFont("Helvetica", "B", 9.5)
		c.setText(ink)
		p.CellFormat(0, 6, c.tr("Requirements not yet confirmed"), "", 1, "L", false, 0, "")
		p.SetFont("Helvetica", "", 8.5)
		for _, r := range unconfirmed {
			c.rowGuard(6)
			c.setText(map[string][3]int{"rejected": red}[r.Confirmation])
			if r.Confirmation != "rejected" {
				c.setText(inkSoft)
			}
			state := "awaiting confirmation"
			if r.Confirmation == "rejected" {
				state = "not accepted"
			}
			p.MultiCell(bodyW, 4.3, c.tr("   •  "+clip(r.Capability, 90)+"  ("+state+")"), "", "L", false)
		}
		p.Ln(3)
	}

	if len(c.d.OpenItems) > 0 {
		p.SetFont("Helvetica", "B", 9.5)
		c.setText(ink)
		p.CellFormat(0, 6, c.tr("Outstanding actions"), "", 1, "L", false, 0, "")
		p.SetFont("Helvetica", "", 8.5)
		c.setText(inkSoft)
		for _, it := range c.d.OpenItems {
			c.rowGuard(6)
			who := "Elastic"
			if it.OwnerSide == "customer" {
				who = c.d.POC.CustomerName
			}
			if it.OwnerName != "" {
				who += " (" + it.OwnerName + ")"
			}
			line := "   •  " + clip(it.Title, 80) + "  —  " + who
			if it.DueOn.Valid {
				line += ", due " + it.DueOn.Time.Format("2 Jan 2006")
			}
			if it.Status == "blocked" {
				line += "  [blocked]"
			}
			p.MultiCell(bodyW, 4.3, c.tr(line), "", "L", false)
		}
	}
}

func (c *doc) useCases() {
	if len(c.d.UseCases) == 0 {
		return
	}
	c.blockStart(50)
	c.h2("Use cases")
	p := c.pdf
	for _, uc := range c.d.UseCases {
		c.rowGuard(18)
		// Sub-points indent beneath their parent story, mirroring the app.
		indent := float64(uc.Depth) * 6
		if indent > 18 {
			indent = 18
		}
		size := 9.5
		if uc.Depth > 0 {
			size = 9
		}
		p.SetFont("Helvetica", "B", size)
		c.setText(ink)
		title := uc.Name
		if uc.Ref != "" {
			title = uc.Ref + "  " + uc.Name
		}
		p.SetX(marginL + indent)
		p.MultiCell(bodyW-indent, 4.8, c.tr(title), "", "L", false)

		p.SetFont("Helvetica", "", 8.5)
		c.setText(inkSoft)
		if uc.ElasticFeatureAlignment != "" {
			p.SetX(marginL + indent)
			p.MultiCell(bodyW-indent, 4.1, c.tr(clip(uc.ElasticFeatureAlignment, 1400)), "", "L", false)
		}
		if uc.POCExample != "" {
			p.Ln(1)
			c.setText(ink)
			p.SetFont("Helvetica", "I", 8.5)
			p.SetX(marginL + indent)
			p.MultiCell(bodyW-indent, 4.1, c.tr("Demonstrated as: "+clip(uc.POCExample, 700)), "", "L", false)
		}

		// The link this section exists for: the story tied to the score.
		if len(uc.Requirements) > 0 {
			confirmed := 0
			for _, r := range uc.Requirements {
				if r.Confirmation == "confirmed" {
					confirmed++
				}
			}
			p.Ln(1)
			p.SetFont("Helvetica", "B", 8.5)
			c.setText(ink)
			p.MultiCell(bodyW, 4.3, c.tr(fmt.Sprintf(
				"Exercises %d requirement%s, %d confirmed:",
				len(uc.Requirements), plural(len(uc.Requirements)), confirmed)), "", "L", false)
			p.SetFont("Helvetica", "", 8.5)
			for _, r := range uc.Requirements {
				c.rowGuard(5)
				switch r.Confirmation {
				case "confirmed":
					c.setText(green)
				case "rejected":
					c.setText(red)
				default:
					c.setText(inkSoft)
				}
				p.MultiCell(bodyW, 4.1, c.tr("   •  "+clip(r.Capability, 95)+"  ("+confWord(r.Confirmation)+")"), "", "L", false)
			}
		}
		p.Ln(4)
	}
}

// ---------------------------------------------------------------- helpers

// blockStart begins a major section. It breaks to a new page only when too
// little room remains, rather than unconditionally -- an unconditional break
// leaves near-empty orphan pages in a short report, which reads as sloppy in a
// document being handed to a customer.
func (c *doc) blockStart(need float64) {
	if c.pdf.GetY()+need > 265 {
		c.pdf.AddPage()
	} else if c.pdf.GetY() > 40 {
		c.pdf.Ln(4)
	}
}

func (c *doc) h2(s string) {
	p := c.pdf
	p.SetFont("Helvetica", "B", 12)
	c.setText(ink)
	p.CellFormat(0, 8, c.tr(s), "", 1, "L", false, 0, "")
	p.SetDrawColor(rule[0], rule[1], rule[2])
	y := p.GetY()
	p.Line(marginL, y, pageW-marginR, y)
	p.Ln(3)
}

func (c *doc) tableHead(cols []string, widths []float64) {
	p := c.pdf
	p.SetFont("Helvetica", "B", 8.5)
	c.setText(inkSoft)
	for i, col := range cols {
		align := "C"
		if i == 0 {
			align = "L"
		}
		p.CellFormat(widths[i], 6, c.tr(col), "B", 0, align, false, 0, "")
	}
	p.Ln(-1)
}

func (c *doc) setText(rgb [3]int) { c.pdf.SetTextColor(rgb[0], rgb[1], rgb[2]) }

// rowGuard starts a new page when the next block would not fit, so rows are not
// split across the page break.
func (c *doc) rowGuard(need float64) {
	if c.pdf.GetY()+need > 277 {
		c.pdf.AddPage()
	}
}

func clip(s string, n int) string {
	s = strings.TrimSpace(strings.ReplaceAll(s, "\n", " "))
	if len(s) <= n {
		return s
	}
	return s[:n-1] + "…"
}

func plural(n int) string {
	if n == 1 {
		return ""
	}
	return "s"
}

func confWord(c string) string {
	switch c {
	case "confirmed":
		return "confirmed"
	case "rejected":
		return "not accepted"
	default:
		return "awaiting confirmation"
	}
}

func fitWord(fit string) string {
	switch fit {
	case "meets":
		return "meets this requirement"
	case "partial":
		return "partially meets this requirement"
	case "no":
		return "does not meet this requirement"
	default:
		return "not assessed"
	}
}
