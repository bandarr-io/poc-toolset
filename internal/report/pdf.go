// Package report renders the customer-facing PDF handed over at POC close.
//
// It draws from store.ReportData, whose types have no field for Elastic-only
// notes. That is deliberate: there is nothing here to forget to strip.
package report

import (
	"bytes"
	_ "embed"
	"fmt"
	"io"
	"strings"

	"github.com/bandarr-io/poc-toolset/internal/richtext"
	"github.com/bandarr-io/poc-toolset/internal/store"
	"github.com/go-pdf/fpdf"
)

// The Elastic wordmark (white, transparent) for the masthead, compiled in so
// the binary stays self-contained.
//
//go:embed assets/elastic-white.png
var elasticLogoWhite []byte

const (
	pageW   = 210.0 // A4 width in mm
	marginL = 15.0
	marginR = 15.0
	bodyW   = pageW - marginL - marginR
)

// The official Elastic palette (see the elastic-colors skill), with tints
// precomputed from exact brand values -- the same mapping as the app: Light
// Teal = confirmed, Yellow = pending, Pink = rejected. Everything stays legible
// in a black-and-white print.
var (
	ink     = [3]int{28, 30, 35}    // Dark Ink
	inkSoft = [3]int{129, 131, 137} // Ink 62% on white
	rule    = [3]int{227, 227, 228} // Ink 14% on white
	band    = [3]int{245, 247, 250} // Light Gray

	elasticBlue = [3]int{11, 100, 221}
	devBlue     = [3]int{16, 28, 63}
	blueTint    = [3]int{235, 243, 252} // Elastic Blue 8% on white
	tealRaw     = [3]int{72, 239, 207}  // Light Teal, for glyph accents only

	green     = [3]int{49, 154, 174}  // Light Teal 55% on Midnight (ok text)
	greenTint = [3]int{222, 252, 246} // Light Teal 18% on white
	amber     = [3]int{168, 133, 26}  // Yellow 62% on Dark Ink (warn text)
	amberTint = [3]int{255, 245, 213} // Yellow 18% on white
	red       = [3]int{193, 67, 126}  // Pink 78% on Dark Ink (danger text)
	redTint   = [3]int{253, 234, 243} // Pink 12% on white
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
	pdf.SetCreator("Touchstone", true)

	dc := &doc{pdf: pdf, tr: pdf.UnicodeTranslatorFromDescriptor("cp1252"), d: data}
	dc.footer()

	pdf.AddPage()
	dc.cover()
	dc.verdict()
	dc.signoffs()
	dc.summary()

	dc.sectionScores()
	dc.chronology()
	dc.requirements()
	dc.demoLog()
	dc.questions()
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
		p := c.pdf
		p.SetY(-16)
		p.SetDrawColor(rule[0], rule[1], rule[2])
		p.Line(marginL, p.GetY(), pageW-marginR, p.GetY())
		p.SetFillColor(elasticBlue[0], elasticBlue[1], elasticBlue[2])
		p.Rect(marginL, p.GetY()+2.4, 1.8, 1.8, "F")
		p.SetFillColor(tealRaw[0], tealRaw[1], tealRaw[2])
		p.Rect(marginL+2.4, p.GetY()+2.4, 1.8, 1.8, "F")
		p.SetY(-13)
		p.SetX(marginL + 6)
		p.SetFont("Helvetica", "", 8)
		c.setText(inkSoft)
		p.CellFormat(bodyW/2, 6, c.tr(c.d.POC.CustomerName+" — Elastic POC report"), "", 0, "L", false, 0, "")
		p.CellFormat(bodyW/2-6, 6, fmt.Sprintf("Page %d", p.PageNo()), "", 0, "R", false, 0, "")
	})
}

func (c *doc) cover() {
	p := c.pdf

	// Masthead: the brand's one dark/bold section, mirroring the app's rail.
	p.SetFillColor(devBlue[0], devBlue[1], devBlue[2])
	p.Rect(0, 0, pageW, 34, "F")

	// The Elastic wordmark, right-aligned in the band. Registered once; fpdf
	// caches by name on subsequent calls.
	p.RegisterImageOptionsReader("elastic-logo",
		fpdf.ImageOptions{ImageType: "PNG"}, bytes.NewReader(elasticLogoWhite))
	// 1439x279 source: at 7mm tall the wordmark is ~36mm wide.
	logoH := 7.0
	logoW := logoH * 1439.0 / 279.0
	p.ImageOptions("elastic-logo", pageW-marginR-logoW, 13.5, logoW, logoH, false,
		fpdf.ImageOptions{ImageType: "PNG"}, 0, "")

	p.SetXY(marginL, 8)
	p.SetFont("Helvetica", "", 9)
	p.SetTextColor(160, 168, 188)
	subtitle := "PROOF OF CONCEPT — OUTCOME REPORT"
	if c.d.Final {
		subtitle = "PROOF OF CONCEPT — FINAL ENGAGEMENT REPORT"
	}
	p.CellFormat(0, 5, c.tr(subtitle), "", 1, "L", false, 0, "")

	p.SetXY(marginL, 14)
	p.SetFont("Helvetica", "B", 22)
	p.SetTextColor(255, 255, 255)
	p.CellFormat(0, 11, c.tr(c.d.POC.CustomerName), "", 1, "L", false, 0, "")

	p.SetXY(marginL, 38)
	p.SetFont("Helvetica", "", 9)
	c.setText(inkSoft)
	line := fmt.Sprintf("Generated %s by %s",
		c.d.GeneratedAt.Format("2 January 2006"), c.d.GeneratedBy)
	p.CellFormat(0, 5, c.tr(line), "", 1, "L", false, 0, "")

	// The customer's logo, when uploaded: top-right of the white area, where a
	// light-background logo belongs.
	if len(c.d.CustomerLogo) > 0 {
		imgType := "PNG"
		if c.d.CustomerLogoType == "image/jpeg" {
			imgType = "JPG"
		}
		opts := fpdf.ImageOptions{ImageType: imgType}
		p.RegisterImageOptionsReader("customer-logo", opts, bytes.NewReader(c.d.CustomerLogo))
		info := p.GetImageInfo("customer-logo")
		if info != nil && info.Height() > 0 {
			h := 11.0
			w := h * info.Width() / info.Height()
			if w > 45 {
				w = 45
				h = w * info.Height() / info.Width()
			}
			p.ImageOptions("customer-logo", pageW-marginR-w, 37, w, h, false, opts, 0, "")
		}
	}
	p.Ln(4)
}

// verdict is the first thing the reader sees, because it is the only thing some
// readers will read.
func (c *doc) verdict() {
	p := c.pdf
	u := c.d.Score

	var label, body string
	var colour, tint [3]int
	switch u.Verdict {
	case "pass":
		label, colour, tint = "PASS", green, greenTint
		body = fmt.Sprintf("All %d requirements agreed to decide this evaluation were confirmed by %s.",
			u.UniversalTotal, c.d.POC.CustomerName)
	case "fail":
		label, colour, tint = "NOT MET", red, redTint
		body = "At least one requirement agreed to decide this evaluation was not accepted."
	case "pending":
		label, colour, tint = "OPEN", amber, amberTint
		body = fmt.Sprintf("%d of %d deciding requirements confirmed. The evaluation is not yet settled.",
			u.UniversalConfirmed, u.UniversalTotal)
	default:
		label, colour, tint = "NOT DEFINED", inkSoft, band
		body = "No requirements were marked as deciding the outcome of this evaluation."
	}

	y := p.GetY()
	p.SetFillColor(tint[0], tint[1], tint[2])
	p.SetDrawColor(rule[0], rule[1], rule[2])
	p.Rect(marginL, y, bodyW, 18, "FD")
	p.SetFillColor(colour[0], colour[1], colour[2])
	p.Rect(marginL, y, 2.2, 18, "F")

	p.SetXY(marginL+7, y+3)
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

	type stat struct{ label, big, small string }
	stats := []stat{
		{"REQUIREMENTS", fmt.Sprint(t.Total), ""},
		{"ELASTIC MEETS", fmt.Sprint(t.FitMeets), fmt.Sprintf("of %d", t.Total)},
		{"DEMONSTRATED", fmt.Sprint(t.Demonstrated), fmt.Sprintf("of %d", t.Total)},
		{"CONFIRMED", fmt.Sprint(t.Confirmed), fmt.Sprintf("of %d", t.Total)},
	}
	if t.Rejected > 0 {
		stats = append(stats, stat{"NOT ACCEPTED", fmt.Sprint(t.Rejected), ""})
	}

	p := c.pdf
	y := p.GetY()
	w := bodyW / float64(len(stats))
	for i, st := range stats {
		x := marginL + float64(i)*w
		p.SetXY(x, y)
		p.SetFont("Helvetica", "", 7)
		c.setText(inkSoft)
		p.CellFormat(w, 4, c.tr(st.label), "", 0, "L", false, 0, "")
		p.SetXY(x, y+4.5)
		p.SetFont("Helvetica", "B", 16)
		if st.label == "NOT ACCEPTED" {
			c.setText(red)
		} else {
			c.setText(ink)
		}
		numW := p.GetStringWidth(st.big) + 1.5
		p.CellFormat(numW, 8, st.big, "", 0, "L", false, 0, "")
		if st.small != "" {
			p.SetFont("Helvetica", "", 8.5)
			c.setText(inkSoft)
			p.CellFormat(0, 8, c.tr(" "+st.small), "", 0, "L", false, 0, "")
		}
	}
	p.SetY(y + 15)
	p.SetDrawColor(rule[0], rule[1], rule[2])
	p.Line(marginL, p.GetY(), pageW-marginR, p.GetY())
	p.Ln(4)
}

func (c *doc) sectionScores() {
	if len(c.d.Sections) == 0 {
		return
	}
	c.h2("Results by capability area")
	widths := []float64{74, 16, 18, 18, 22, 32}
	c.tableHead([]string{"Capability area", "Total", "Meets", "Shown", "Confirmed", "Progress"}, widths)

	p := c.pdf
	p.SetFont("Helvetica", "", 9)
	for _, s := range c.d.Sections {
		c.rowGuard(7)
		c.setText(ink)
		p.CellFormat(widths[0], 7, c.tr(clip(s.Name, 44)), "B", 0, "L", false, 0, "")
		for i, v := range []int{s.Score.Total, s.Score.FitMeets, s.Score.Demonstrated, s.Score.Confirmed} {
			p.CellFormat(widths[i+1], 7, fmt.Sprint(v), "B", 0, "C", false, 0, "")
		}
		// Progress: shown as a light band, confirmed as the teal fill on top.
		bx, by := p.GetX()+2, p.GetY()+2.4
		bw := widths[5] - 6
		p.SetFillColor(band[0], band[1], band[2])
		p.Rect(bx, by, bw, 2.2, "F")
		if s.Score.Total > 0 {
			shownW := bw * float64(s.Score.Demonstrated) / float64(s.Score.Total)
			confW := bw * float64(s.Score.Confirmed) / float64(s.Score.Total)
			if shownW > 0 {
				p.SetFillColor(rule[0], rule[1], rule[2])
				p.Rect(bx, by, shownW, 2.2, "F")
			}
			if confW > 0 {
				p.SetFillColor(green[0], green[1], green[2])
				p.Rect(bx, by, confW, 2.2, "F")
			}
		}
		p.CellFormat(widths[5], 7, "", "B", 0, "C", false, 0, "")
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
		p.SetFillColor(band[0], band[1], band[2])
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
	if r.IsUniversal {
		// KEY REQ chip: blue tint, blue text, then the title beside it.
		const chipW, chipH = 17.0, 4.6
		x, y := p.GetX(), p.GetY()
		p.SetFillColor(blueTint[0], blueTint[1], blueTint[2])
		p.SetDrawColor(elasticBlue[0], elasticBlue[1], elasticBlue[2])
		p.RoundedRect(x, y+0.2, chipW, chipH, 1.6, "1234", "FD")
		p.SetFont("Helvetica", "B", 6.5)
		c.setText(elasticBlue)
		p.SetXY(x, y+0.2)
		p.CellFormat(chipW, chipH, "KEY REQ", "", 0, "C", false, 0, "")
		p.SetFont("Helvetica", "B", 9.5)
		c.setText(ink)
		p.SetXY(x+chipW+2.5, y)
		p.MultiCell(bodyW-chipW-2.5, 4.8, c.tr(r.Capability), "", "L", false)
	} else {
		p.MultiCell(bodyW, 4.8, c.tr(r.Capability), "", "L", false)
	}

	if r.Description != "" {
		p.SetFont("Helvetica", "", 8.5)
		c.setText(inkSoft)
		c.writeProse(clipProse(r.Description, 600), 4.1)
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
		// The whole thread when short or in a final report; otherwise the most
		// recent five.
		start := 0
		if !c.d.Final && len(r.Comments) > 5 {
			start = len(r.Comments) - 5
			p.MultiCell(bodyW, 4.0, c.tr(fmt.Sprintf(
				"Discussion (%d comments, most recent shown):", len(r.Comments))), "", "L", false)
		}
		for _, cm := range r.Comments[start:] {
			c.rowGuard(5)
			p.SetFont("Helvetica", "I", 8)
			p.MultiCell(bodyW, 4.0, c.tr(fmt.Sprintf(
				"   — %s, %s:", cm.Author, cm.At.Format("2 Jan"))), "", "L", false)
			p.SetX(marginL + 4)
			p.SetFont("Helvetica", "", 8)
			c.writeProse(clipProse(cm.Body, 180), 4.0)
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
			c.writeProse(clipProse(d.Notes, 400), 4.1)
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
		if len(d.Attendees) > 0 {
			p.SetFont("Helvetica", "I", 8)
			// The count leads because it is the question asked first -- how well
			// attended was this? -- and the names answer the follow-up.
			p.MultiCell(bodyW, 4.0, c.tr(fmt.Sprintf("Attended by %d: %s",
				len(d.Attendees), clip(strings.Join(d.Attendees, ", "), 150))), "", "L", false)
		}
		if len(d.EvidenceFiles) > 0 {
			p.SetFont("Helvetica", "I", 8)
			p.MultiCell(bodyW, 4.0, c.tr(fmt.Sprintf("Evidence on file (%d): %s",
				len(d.EvidenceFiles), clip(strings.Join(d.EvidenceFiles, ", "), 140))), "", "L", false)
		}
		p.Ln(3)
	}
}

// questions renders the answered ones as content. The unanswered ones are a
// gap, so they belong under "Open items and gaps" instead and are listed there.
func (c *doc) questions() {
	var answered []store.ReportQuestion
	for _, q := range c.d.Questions {
		if q.Status == "answered" && q.Answer != "" {
			answered = append(answered, q)
		}
	}
	if len(answered) == 0 {
		return
	}

	c.blockStart(50)
	c.h2("Questions and answers")
	p := c.pdf

	for _, q := range answered {
		c.rowGuard(16)
		p.SetFont("Helvetica", "B", 9.5)
		c.setText(ink)
		p.MultiCell(bodyW, 4.8, c.tr(clip(q.Question, 200)), "", "L", false)

		if q.Context != "" {
			p.SetFont("Helvetica", "I", 8.5)
			c.setText(inkSoft)
			c.writeProse(clipProse(q.Context, 300), 4.1)
		}

		p.SetFont("Helvetica", "", 8.5)
		c.setText(inkSoft)
		c.writeProse(clipProse(q.Answer, 600), 4.3)

		attribution := ""
		if q.AnsweredBy != "" {
			attribution = "Answered by " + q.AnsweredBy
		}
		if q.AnsweredAt.Valid {
			if attribution == "" {
				attribution = "Answered"
			}
			attribution += " on " + q.AnsweredAt.Time.Format("2 January 2006")
		}
		if attribution != "" {
			p.SetFont("Helvetica", "I", 8)
			p.MultiCell(bodyW, 4.0, c.tr(attribution), "", "L", false)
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
	var unanswered []store.ReportQuestion
	for _, q := range c.d.Questions {
		if q.Status != "answered" || q.Answer == "" {
			unanswered = append(unanswered, q)
		}
	}
	if len(unconfirmed) == 0 && len(c.d.OpenItems) == 0 && len(c.d.DoneItems) == 0 &&
		len(unanswered) == 0 {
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

	if len(unanswered) > 0 {
		p.SetFont("Helvetica", "B", 9.5)
		c.setText(ink)
		p.CellFormat(0, 6, c.tr("Questions still open"), "", 1, "L", false, 0, "")
		p.SetFont("Helvetica", "", 8.5)
		c.setText(inkSoft)
		for _, q := range unanswered {
			c.rowGuard(6)
			who := "Elastic"
			if q.OwnerSide == "customer" {
				who = c.d.POC.CustomerName
			}
			line := "   •  " + clip(q.Question, 90) + "  —  " + who + " to answer"
			if q.DueOn.Valid {
				line += ", due " + q.DueOn.Time.Format("2 Jan 2006")
			}
			p.MultiCell(bodyW, 4.3, c.tr(line), "", "L", false)
		}
		p.Ln(3)
	}

	if len(c.d.DoneItems) > 0 {
		p.SetFont("Helvetica", "B", 9.5)
		c.setText(ink)
		p.CellFormat(0, 6, c.tr("Completed actions"), "", 1, "L", false, 0, "")
		p.SetFont("Helvetica", "", 8.5)
		c.setText(inkSoft)
		for _, it := range c.d.DoneItems {
			c.rowGuard(6)
			who := "Elastic"
			if it.OwnerSide == "customer" {
				who = c.d.POC.CustomerName
			}
			line := "   •  " + clip(it.Title, 80) + "  —  " + who
			if it.CompletedAt.Valid {
				line += ", done " + it.CompletedAt.Time.Format("2 Jan 2006")
			}
			p.MultiCell(bodyW, 4.3, c.tr(line), "", "L", false)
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
			c.writeProse(clipProse(uc.ElasticFeatureAlignment, 1400), 4.1)
		}
		if uc.POCExample != "" {
			p.Ln(1)
			c.setText(ink)
			p.SetFont("Helvetica", "I", 8.5)
			p.SetX(marginL + indent)
			p.MultiCell(bodyW-indent, 4.1, c.tr("Demonstrated as:"), "", "L", false)
			p.SetX(marginL + indent)
			c.writeProse(clipProse(uc.POCExample, 700), 4.1)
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

// signoffs renders the customer's formal acceptances -- the engagement-level
// act the per-requirement confirmations build toward. A teal band per
// signature: name, typed signature, date, and any note the signer left.
func (c *doc) signoffs() {
	if len(c.d.Signoffs) == 0 {
		return
	}
	p := c.pdf
	for _, so := range c.d.Signoffs {
		c.rowGuard(35)
		y := p.GetY()
		const h = 15.0
		p.SetFillColor(greenTint[0], greenTint[1], greenTint[2])
		p.SetDrawColor(rule[0], rule[1], rule[2])
		p.Rect(marginL, y, bodyW, h, "FD")
		p.SetFillColor(green[0], green[1], green[2])
		p.Rect(marginL, y, 2.2, h, "F")

		p.SetXY(marginL+7, y+3)
		p.SetFont("Helvetica", "B", 9.5)
		c.setText(green)
		p.CellFormat(45, 5, c.tr("FORMALLY ACCEPTED"), "", 0, "L", false, 0, "")
		p.SetFont("Helvetica", "", 9)
		c.setText(ink)
		p.CellFormat(0, 5, c.tr(fmt.Sprintf("by %s on %s", so.SignerName, so.CreatedAt.Format("2 January 2006"))),
			"", 0, "L", false, 0, "")

		p.SetXY(marginL+7, y+8.5)
		p.SetFont("Helvetica", "I", 9)
		c.setText(inkSoft)
		p.CellFormat(0, 5, c.tr("Signed: "+so.TypedSignature+"  ·  "+so.SignerEmail), "", 0, "L", false, 0, "")
		p.SetY(y + h + 3)
		if so.Note != "" {
			p.SetX(marginL + 7)
			p.SetFont("Helvetica", "", 8.5)
			c.writeProse(clipProse(so.Note, 500), 4.1)
		}
		p.Ln(1)
	}
	p.Ln(2)
}

// chronology renders the engagement's dated history -- final reports only.
func (c *doc) chronology() {
	if !c.d.Final || len(c.d.Timeline) == 0 {
		return
	}
	c.blockStart(50)
	c.h2("Engagement chronology")
	p := c.pdf
	var lastDay string
	for _, e := range c.d.Timeline {
		c.rowGuard(6)
		day := e.At.Format("2 Jan 2006")
		p.SetFont("Helvetica", "B", 8.5)
		c.setText(inkSoft)
		if day == lastDay {
			p.CellFormat(26, 5, "", "", 0, "L", false, 0, "")
		} else {
			p.CellFormat(26, 5, c.tr(day), "", 0, "L", false, 0, "")
			lastDay = day
		}
		p.SetFont("Helvetica", "", 9)
		c.setText(ink)
		p.MultiCell(bodyW-26, 5, c.tr(e.What), "", "L", false)
	}
	p.Ln(3)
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
	y := p.GetY()
	p.SetDrawColor(rule[0], rule[1], rule[2])
	p.Line(marginL, y, pageW-marginR, y)
	// Brand accent: a short Elastic Blue segment over the hairline. Restore the
	// hairline draw state afterwards -- table borders inherit the current color.
	p.SetDrawColor(elasticBlue[0], elasticBlue[1], elasticBlue[2])
	p.SetLineWidth(0.8)
	p.Line(marginL, y, marginL+16, y)
	p.SetLineWidth(0.2)
	p.SetDrawColor(rule[0], rule[1], rule[2])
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

// writeProse draws stored description text. HTML (bold/italic/lists/links)
// and legacy markdown/plain URLs both become fpdf HTMLBasic so links stay
// clickable. Ink is inkSoft; links are Elastic Blue.
func (c *doc) writeProse(s string, h float64) {
	basic := toPDFHTML(s)
	if strings.TrimSpace(basic) == "" {
		return
	}
	p := c.pdf
	html := p.HTMLBasicNew()
	html.Link.ClrR, html.Link.ClrG, html.Link.ClrB = elasticBlue[0], elasticBlue[1], elasticBlue[2]
	html.Link.Underscore = true
	c.setText(inkSoft)
	html.Write(h, c.tr(basic))
	p.Ln(h)
}

// clipProse must not slice HTML mid-tag. Plain text still flattens newlines.
func clipProse(s string, n int) string {
	if richtext.LooksLikeHTML(s) {
		return s
	}
	return clip(s, n)
}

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
	case "exceeds":
		return "exceeds this requirement"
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
