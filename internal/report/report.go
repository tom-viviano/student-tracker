// Package report renders the PDF status report.
package report

import (
	"fmt"
	"io"
	"strconv"
	"time"

	"codeberg.org/go-pdf/fpdf"

	"student-tracker/internal/store"
)

// Data is everything the report shows. From/To bound the "recent" period.
type Data struct {
	Student        string
	Generated      time.Time
	Days           int
	From, To       string
	TrackHours     []store.TrackHours
	ActiveGoals    []store.Goal
	CompletedGoals []store.Goal
	Doing          []store.Activity
	Done           []store.Activity // finished in the period
	Upcoming       []store.Activity // unfinished, scheduled in the next week
}

type doc struct {
	*fpdf.Fpdf
	tr    func(string) string
	left  float64
	width float64 // printable width
	pageH float64
}

// Write renders the report as a PDF to w.
func Write(w io.Writer, d Data) error {
	pdf := fpdf.New("P", "mm", "Letter", "")
	const margin = 18.0
	pdf.SetMargins(margin, margin, margin)
	pdf.SetAutoPageBreak(true, margin)
	pageW, pageH := pdf.GetPageSize()
	p := &doc{Fpdf: pdf, tr: pdf.UnicodeTranslatorFromDescriptor(""), left: margin, width: pageW - 2*margin, pageH: pageH}

	pdf.SetTitle(p.tr("Student progress report"), false)
	pdf.SetFooterFunc(func() {
		pdf.SetY(-12)
		pdf.SetFont("Helvetica", "", 8)
		pdf.SetTextColor(120, 120, 120)
		pdf.CellFormat(0, 5, fmt.Sprintf("Page %d", pdf.PageNo()), "", 0, "C", false, 0, "")
	})
	pdf.AddPage()

	// Header
	pdf.SetFont("Helvetica", "B", 20)
	pdf.SetTextColor(20, 20, 20)
	title := "Progress report"
	if d.Student != "" {
		title = d.Student + " - progress report"
	}
	pdf.MultiCell(0, 9, p.tr(title), "", "L", false)
	pdf.SetFont("Helvetica", "", 10)
	pdf.SetTextColor(100, 100, 100)
	pdf.MultiCell(0, 5, p.tr(fmt.Sprintf("Generated %s. Recent activity covers the last %d days (%s to %s).",
		d.Generated.Format("Monday, January 2, 2006"), d.Days, longDate(d.From), longDate(d.To))), "", "L", false)

	// Hours by track
	p.heading("Hours logged, last " + strconv.Itoa(d.Days) + " days")
	var total, max float64
	for _, th := range d.TrackHours {
		total += th.Hours
		if th.Hours > max {
			max = th.Hours
		}
	}
	if len(d.TrackHours) == 0 {
		p.note("No tracks yet.")
	}
	for _, th := range d.TrackHours {
		p.room(7)
		y := pdf.GetY()
		p.body()
		pdf.CellFormat(50, 6, p.fit(th.Name, 50), "", 0, "L", false, 0, "")
		barW := p.width - 50 - 22
		frac := 0.0
		if max > 0 {
			frac = th.Hours / max
		}
		p.bar(p.left+50, y+1.5, barW, 3, frac, th.Color)
		pdf.SetX(p.left + p.width - 22)
		pdf.CellFormat(22, 6, hours(th.Hours)+" h", "", 1, "R", false, 0, "")
	}
	if len(d.TrackHours) > 0 {
		pdf.SetFont("Helvetica", "B", 10)
		pdf.CellFormat(p.width, 6, "Total "+hours(total)+" h", "", 1, "R", false, 0, "")
	}

	// Current goals
	p.heading("Current goals")
	if len(d.ActiveGoals) == 0 {
		p.note("No active goals.")
	}
	for _, g := range d.ActiveGoals {
		p.goal(g)
	}

	p.heading("Working on now")
	p.activities(d.Doing, "Nothing marked as in progress.", false)

	p.heading("Finished in the last " + strconv.Itoa(d.Days) + " days")
	if len(d.CompletedGoals) > 0 {
		for _, g := range d.CompletedGoals {
			p.room(6)
			pdf.SetFont("Helvetica", "B", 10)
			pdf.SetTextColor(20, 20, 20)
			pdf.CellFormat(p.width, 6, p.fit("Goal completed: "+g.Title+" ("+g.TrackName+"), "+shortDate(g.CompletedAt)+", "+hours(g.LoggedHours)+" h", p.width), "", 1, "L", false, 0, "")
		}
	}
	p.activities(d.Done, "No activities finished in this period.", true)

	p.heading("Coming up, next 7 days")
	p.activities(d.Upcoming, "Nothing scheduled.", false)

	return pdf.Output(w)
}

// room starts a new page unless at least h mm are left on this one, so a
// block is never split across pages.
func (p *doc) room(h float64) {
	if p.GetY()+h > p.pageH-18 {
		p.AddPage()
	}
}

func (p *doc) body() {
	p.SetFont("Helvetica", "", 10)
	p.SetTextColor(20, 20, 20)
}

func (p *doc) heading(s string) {
	p.room(30)
	p.Ln(6)
	p.SetFont("Helvetica", "B", 13)
	p.SetTextColor(20, 20, 20)
	p.CellFormat(p.width, 7, p.tr(s), "", 1, "L", false, 0, "")
	p.SetDrawColor(200, 200, 200)
	y := p.GetY()
	p.Line(p.left, y, p.left+p.width, y)
	p.Ln(2)
}

func (p *doc) note(s string) {
	p.SetFont("Helvetica", "I", 10)
	p.SetTextColor(120, 120, 120)
	p.CellFormat(p.width, 6, p.tr(s), "", 1, "L", false, 0, "")
}

// bar draws a progress bar filled to frac (0-1) in the given hex colour.
func (p *doc) bar(x, y, w, h, frac float64, hex string) {
	p.SetFillColor(228, 228, 228)
	p.Rect(x, y, w, h, "F")
	if frac > 0 {
		if frac > 1 {
			frac = 1
		}
		r, g, b := rgb(hex)
		p.SetFillColor(r, g, b)
		p.Rect(x, y, w*frac, h, "F")
	}
}

func (p *doc) goal(g store.Goal) {
	p.room(20)
	p.SetFont("Helvetica", "B", 10.5)
	p.SetTextColor(20, 20, 20)
	p.CellFormat(p.width-30, 6, p.fit(g.Title, p.width-30), "", 0, "L", false, 0, "")
	p.SetFont("Helvetica", "", 10)
	p.CellFormat(30, 6, strconv.Itoa(g.Percent())+"%", "", 1, "R", false, 0, "")
	// Inset by the 1 mm cell padding so the bar lines up with the text.
	p.bar(p.left+1, p.GetY()+0.5, p.width-2, 3, float64(g.Percent())/100, g.TrackColor)
	p.Ln(5)

	detail := g.TrackName + "  |  " + hours(g.LoggedHours) + " h logged"
	if g.EstimateHours > 0 {
		detail += " of " + hours(g.EstimateHours) + " h estimated"
	}
	if g.ActivityCount > 0 {
		detail += fmt.Sprintf("  |  %d of %d activities done", g.DoneCount, g.ActivityCount)
	}
	if g.TargetDate != "" {
		detail += "  |  target " + shortDate(g.TargetDate)
	}
	p.SetFont("Helvetica", "", 9)
	p.SetTextColor(100, 100, 100)
	p.CellFormat(p.width, 5, p.fit(detail, p.width), "", 1, "L", false, 0, "")
	p.Ln(2)
}

// activities prints one line per activity: date, title, goal, hours. With
// actual set the hours column shows time logged, otherwise time planned.
func (p *doc) activities(list []store.Activity, empty string, actual bool) {
	if len(list) == 0 {
		p.note(empty)
		return
	}
	const dateW, hoursW = 24.0, 16.0
	rest := p.width - dateW - hoursW
	titleW := rest * 0.55
	for _, a := range list {
		p.room(6)
		p.SetFont("Helvetica", "", 9)
		p.SetTextColor(100, 100, 100)
		p.CellFormat(dateW, 5.5, shortDate(a.Date), "", 0, "L", false, 0, "")
		p.body()
		p.CellFormat(titleW, 5.5, p.fit(a.Title, titleW-2), "", 0, "L", false, 0, "")
		p.SetFont("Helvetica", "", 9)
		p.SetTextColor(100, 100, 100)
		p.CellFormat(rest-titleW, 5.5, p.fit(a.GoalTitle+" ("+a.TrackName+")", rest-titleW-2), "", 0, "L", false, 0, "")
		h := a.PlannedHours
		if actual {
			h = a.ActualHours
		}
		p.body()
		p.CellFormat(hoursW, 5.5, hours(h)+" h", "", 1, "R", false, 0, "")
	}
}

// fit converts s to the PDF's encoding and shortens it to fit in w mm at the
// current font.
func (p *doc) fit(s string, w float64) string {
	out := p.tr(s)
	if p.GetStringWidth(out) <= w {
		return out
	}
	r := []rune(s)
	for len(r) > 1 {
		r = r[:len(r)-1]
		out = p.tr(string(r)) + "..."
		if p.GetStringWidth(out) <= w {
			break
		}
	}
	return out
}

func hours(v float64) string { return strconv.FormatFloat(float64(int(v*100+0.5))/100, 'f', -1, 64) }

func shortDate(d string) string {
	t, err := time.Parse("2006-01-02", d)
	if err != nil {
		return "-"
	}
	return t.Format("Jan 2, 2006")
}

func longDate(d string) string {
	t, err := time.Parse("2006-01-02", d)
	if err != nil {
		return d
	}
	return t.Format("January 2, 2006")
}

func rgb(hex string) (int, int, int) {
	if len(hex) == 7 && hex[0] == '#' {
		if v, err := strconv.ParseUint(hex[1:], 16, 32); err == nil {
			return int(v >> 16), int(v >> 8 & 0xff), int(v & 0xff)
		}
	}
	return 79, 107, 237
}
