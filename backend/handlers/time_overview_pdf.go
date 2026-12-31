package handlers

import (
	"bytes"
	"fmt"
	"math"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/jung-kurt/gofpdf"
	"github.com/tonk/warmdesk/database"
	"github.com/tonk/warmdesk/middleware"
	"github.com/tonk/warmdesk/models"
)

// GetOverviewNormPDF renders the Norm overview (GET /overview/norm) of one
// user's year as a landscape A4 PDF: the year cards, the norm basis line, the
// month table with totals and the public holidays on weekdays.
// Route: GET /api/v1/time-entries/overview/norm/pdf
// Query params: year, user_id (admins / time-tracking viewers), lang, font.
func GetOverviewNormPDF(c *gin.Context) {
	sc, status, msg := loadOverviewScope(c)
	if status != 0 {
		c.JSON(status, gin.H{"error": msg})
		return
	}
	o := buildNormOverview(sc)
	pc := loadOverviewPDFContext(c, sc)
	// ?months=1 adds a page per month with that month's days.
	withMonths := c.Query("months") == "1" || c.Query("months") == "true"
	buf, err := buildNormOverviewPDF(o, pc, withMonths)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "pdf generation failed"})
		return
	}
	filename := fmt.Sprintf("norm-overview-%d.pdf", o.Year)
	sendPDF(c, filename, buf)
}

// overviewPDFContext is what every overview PDF needs besides its data: the
// labels, fonts, company branding, employee name and the user's date format.
type overviewPDFContext struct {
	lb         overviewPDFLabels
	tr         pdfI18n
	ff         string
	company    string
	logo       string
	employee   string
	dateLayout string
	pageNums   bool   // "show page numbers" export option
	distUnit   string // "km" | "mi" — label only; distances are stored as entered
}

func loadOverviewPDFContext(c *gin.Context, sc *overviewScope) overviewPDFContext {
	var requester models.User
	database.DB.First(&requester, middleware.GetUserID(c))

	ff := "FreeSans"
	if requester.Font != "" {
		ff = pdfFontFamily(requester.Font)
	}
	if fam, ok := pdfFontFromParam(c.Query("font")); ok {
		ff = fam
	}
	unit := overviewDistanceUnit(c.Query("distance_unit"), requester.DistanceUnit)
	settings := loadAllSettings()
	company := settings[settingCompanyName]
	if company == "" {
		company = "WarmDesk"
	}
	return overviewPDFContext{
		lb:         overviewPDFLabelsFromLang(pdfLang(c)).forUnit(unit),
		tr:         pdfI18nFromLang(pdfLang(c)),
		ff:         ff,
		company:    company,
		logo:       settings[settingCompanyLogo],
		employee:   userDisplayName(sc.UserID),
		dateLayout: jsDateOnlyToGoLayout(requester.DateTimeFormat),
		pageNums:   showPageNumbersParam(c),
		distUnit:   unit,
	}
}

func sendPDF(c *gin.Context, filename string, buf bytes.Buffer) {
	c.Header("Content-Disposition", `attachment; filename="`+filename+`"`)
	c.Data(http.StatusOK, "application/pdf", buf.Bytes())
}

// startOverviewPDF opens a landscape page with the document header and footer
// and returns the PDF and the Y position below the header.
func startOverviewPDF(pc overviewPDFContext, title string) (*gofpdf.Fpdf, float64) {
	pdf := newLandscapePDF(pc.ff)
	pdf.SetTitle(title, true)
	pdf.SetAuthor(pc.employee, true)
	pdf.SetSubject(pc.company+" — "+title, true)
	pdf.SetCreator(pc.company, true)
	setGridFooter(pdf, pc.ff, pc.company, title, pc.tr, pc.pageNums)
	pdf.AddPage()
	return pdf, drawGridDocHeader(pdf, pc.ff, pc.logo, pc.company, pc.employee, title)
}

// overviewCard is one figure in a row of summary cards.
type overviewCard struct {
	label, value string
	color        rgb
}

// drawOverviewCards draws a row of equal-width summary cards at y (small
// muted label above a bold value) and returns the Y below the row.
func drawOverviewCards(pdf *gofpdf.Fpdf, ff string, y float64, cards []overviewCard) float64 {
	const gap = 2.0
	cardW := (gBodyW - gap*float64(len(cards)-1)) / float64(len(cards))
	const cardH = 14.0
	for i, cd := range cards {
		x := gMargin + float64(i)*(cardW+gap)
		setFill(pdf, gClrHdrFill)
		setDraw(pdf, rgb{220, 225, 235})
		pdf.SetLineWidth(0.2)
		pdf.RoundedRect(x, y, cardW, cardH, 1.5, "1234", "FD")
		pdf.SetXY(x+2, y+1.5)
		pdf.SetFont(ff, "", 7)
		setTxt(pdf, gClrMuted)
		pdf.CellFormat(cardW-4, 4, truncStr(cd.label, 34), "", 2, "L", false, 0, "")
		pdf.SetX(x + 2)
		pdf.SetFont(ff, "B", 12)
		setTxt(pdf, cd.color)
		pdf.CellFormat(cardW-4, 7, cd.value, "", 0, "L", false, 0, "")
	}
	return y + cardH + 3
}

// drawOdometerSection draws the odometer readings and the business/private
// split of the Travel overview (the cards at the top of the Travel tab):
// readings on 1 January and 31 December, the distance driven in total, the
// business part and the private rest. Missing readings show "–"; a negative
// private figure is red and followed by the same warning as on screen.
func drawOdometerSection(pdf *gofpdf.Fpdf, pc overviewPDFContext, o TravelOverview, y float64) float64 {
	lb, ff := pc.lb, pc.ff
	opt := func(v *float64) string {
		if v == nil {
			return "–"
		}
		return fmtDistance(*v)
	}
	privColor := gClrText
	if o.PrivateKm != nil && *o.PrivateKm < 0 {
		privColor = gClrDanger
	}

	pdf.SetXY(gMargin, y)
	pdf.SetFont(ff, "B", 10)
	setTxt(pdf, gClrText)
	pdf.CellFormat(gBodyW, 6, lb.OdometerTitle, "", 1, "L", false, 0, "")
	y = drawOverviewCards(pdf, ff, pdf.GetY(), []overviewCard{
		{lb.OdometerStart, opt(o.OdometerStart), gClrText},
		{lb.OdometerEnd, opt(o.OdometerEnd), gClrText},
		{lb.OdometerTotal, opt(o.TotalKm), gClrText},
		{lb.OdometerBusiness, fmtDistance(o.BusinessKm), gClrText},
		{lb.OdometerPrivate, opt(o.PrivateKm), privColor},
	})
	if o.PrivateKm != nil && *o.PrivateKm < 0 {
		pdf.SetXY(gMargin, y-1)
		pdf.SetFont(ff, "", 8.5)
		setTxt(pdf, gClrDanger)
		pdf.MultiCell(gBodyW, 4.5, lb.OdometerNegative, "", "L", false)
		y = pdf.GetY() + 1
	}
	if len(o.OdometerCars) > 0 {
		y = drawOdometerCars(pdf, pc, o.OdometerCars, y)
	}
	return y
}

// drawOdometerCars draws the table with the readings per car of a year with
// car changes, continuing on a new page when needed.
func drawOdometerCars(pdf *gofpdf.Fpdf, pc overviewPDFContext, cars []odometerCar, y float64) float64 {
	lb, ff := pc.lb, pc.ff
	heads := []string{lb.OdometerFrom, lb.OdometerTo, lb.OdometerCarStart, lb.OdometerCarEnd, lb.OdometerDriven}
	widths := []float64{35, 35, 35, 35, 35}
	date := func(s string) string {
		t, err := time.Parse("2006-01-02", s)
		if err != nil {
			return s
		}
		return t.Format(pc.dateLayout)
	}
	opt := func(v *float64) string {
		if v == nil {
			return "–"
		}
		return fmtDistance(*v)
	}
	_, pageH := pdf.GetPageSize()
	_, _, _, bottom := pdf.GetMargins()
	header := func(y float64) float64 {
		pdf.SetXY(gMargin, y)
		pdf.SetFont(ff, "B", 10)
		setTxt(pdf, gClrText)
		pdf.CellFormat(gBodyW, 6, lb.OdometerCars, "", 1, "L", false, 0, "")
		return drawOverviewTableHeader(pdf, ff, pdf.GetY(), heads, widths, 2)
	}
	y = header(y)
	for _, c := range cars {
		if y+6 > pageH-bottom-8 {
			pdf.AddPage()
			y = header(pdf.GetY())
		}
		pdf.SetXY(gMargin, y)
		pdf.SetFont(ff, "", 8)
		setTxt(pdf, gClrText)
		for i, v := range []string{date(c.From), date(c.To), opt(c.Start), opt(c.End), opt(c.Km)} {
			align := "R"
			if i < 2 {
				align = "L"
			}
			pdf.CellFormat(widths[i], 5.5, v, "B", 0, align, false, 0, "")
		}
		y += 5.5
	}
	return y + 3
}

// drawOverviewTableHeader draws a table header row at y and returns the Y
// below it. Labels wrap between words and all cells are as tall as the
// tallest one; a label whose longest word does not fit gets a smaller font
// instead of being broken inside that word ("Niet-geboekte"). The first
// leftCols columns are left-aligned, the others right-aligned.
// alsoLeft lists further (e.g. trailing text) columns whose header is
// left-aligned like their values.
func drawOverviewTableHeader(pdf *gofpdf.Fpdf, ff string, y float64, heads []string, widths []float64, leftCols int, alsoLeft ...int) float64 {
	const lineH = 3.6
	sizes := make([]float64, len(heads))
	maxLines := 1
	for i, h := range heads {
		size := 7.5
		for ; size > 5; size -= 0.5 {
			pdf.SetFont(ff, "B", size)
			fits := true
			for _, word := range strings.Fields(h) {
				if pdf.GetStringWidth(word) > widths[i]-2 {
					fits = false
					break
				}
			}
			if fits {
				break
			}
		}
		sizes[i] = size
		pdf.SetFont(ff, "B", size)
		if n := len(wrapWords(pdf, h, widths[i]-2)); n > maxLines {
			maxLines = n
		}
	}
	hdrH := float64(maxLines)*lineH + 2
	x := gMargin
	for i, h := range heads {
		w := widths[i]
		setFill(pdf, gClrPrimary)
		pdf.Rect(x, y, w, hdrH, "F")
		setTxt(pdf, gClrWhite)
		align := "R"
		if i < leftCols {
			align = "L"
		}
		for _, l := range alsoLeft {
			if i == l {
				align = "L"
			}
		}
		pdf.SetFont(ff, "B", sizes[i])
		lines := wrapWords(pdf, h, w-2)
		ty := y + (hdrH-float64(len(lines))*lineH)/2
		for _, ln := range lines {
			pdf.SetXY(x+1, ty)
			pdf.CellFormat(w-2, lineH, ln, "", 0, align, false, 0, "")
			ty += lineH
		}
		x += w
	}
	return y + hdrH
}

// overviewDistanceUnit picks the distance unit label: the ?distance_unit=
// export option, else the requester's own preference; "miles"/"mi" → "mi",
// anything else "km". Distances are stored as entered, so this only changes
// labels, never numbers — the same as the report and invoice exports.
func overviewDistanceUnit(param, pref string) string {
	u := strings.ToLower(strings.TrimSpace(param))
	if u == "" {
		u = strings.ToLower(strings.TrimSpace(pref))
	}
	if u == "mi" || u == "miles" {
		return "mi"
	}
	return "km"
}

// forUnit fills in the distance unit: the "{unit}" placeholder becomes km or
// mi, and with miles the Kilometres column is headed "Miles".
func (l overviewPDFLabels) forUnit(unit string) overviewPDFLabels {
	if unit == "mi" {
		l.Kilometres = l.Miles
		l.OdometerTitle = l.OdometerTitleMi
		l.OdometerNegative = l.OdometerNegativeMi
	}
	for _, f := range []*string{&l.DistanceKm, &l.OdometerTotal, &l.OdometerBusiness, &l.OdometerPrivate, &l.OdometerDriven} {
		*f = strings.ReplaceAll(*f, "{unit}", unit)
	}
	return l
}

func overviewPDFLabelsFromLang(lang string) overviewPDFLabels {
	code := strings.ToLower(lang)
	if i := strings.IndexByte(code, '-'); i > 0 {
		code = code[:i]
	}
	if l, ok := overviewPDFTranslations[code]; ok {
		return l
	}
	return overviewPDFTranslations["en"]
}

// fmtHMSigned formats minutes as H:MM, negative with "-", positive with "+"
// (like fmtSignedHM in the frontend); 0 is "0:00".
func fmtHMSigned(m int) string {
	switch {
	case m > 0:
		return "+" + fmtHM(m)
	case m < 0:
		return "-" + fmtHM(-m)
	}
	return "0:00"
}

// fmtHM formats a non-negative number of minutes as H:MM.
func fmtHM(m int) string {
	if m < 0 {
		return "-" + fmtHM(-m)
	}
	return fmt.Sprintf("%d:%02d", m/60, m%60)
}

// fmtDays formats a day count with at most two decimals (1, 1.5, 0.25).
func fmtDays(d float64) string {
	return strconv.FormatFloat(math.Round(d*100)/100, 'f', -1, 64)
}

// wrapWords breaks text into lines of at most w mm in the current font,
// only between words. gofpdf's SplitLines measures UTF-8 fonts per byte and
// breaks words like "Viðmiðsdagar" in the middle, so GetStringWidth is used.
// A single word wider than w gets a line of its own.
func wrapWords(pdf *gofpdf.Fpdf, text string, w float64) []string {
	var lines []string
	cur := ""
	for _, word := range strings.Fields(text) {
		next := word
		if cur != "" {
			next = cur + " " + word
		}
		if cur != "" && pdf.GetStringWidth(next) > w {
			lines = append(lines, cur)
			cur = word
			continue
		}
		cur = next
	}
	if cur != "" {
		lines = append(lines, cur)
	}
	return lines
}

// capitalize upper-cases the first letter ("januari" → "Januari").
func capitalize(s string) string {
	r := []rune(s)
	if len(r) == 0 {
		return s
	}
	return strings.ToUpper(string(r[:1])) + string(r[1:])
}

var (
	nClrPos = rgb{22, 128, 61} // green — booked over the norm
	nClrNeg = gClrDanger       // red — booked under the norm
)

func diffColor(m int) rgb {
	switch {
	case m > 0:
		return nClrPos
	case m < 0:
		return nClrNeg
	}
	return gClrText
}

// signedColor colours a signed "+h:mm" / "-h:mm" cell like diffColor.
func signedColor(v string) rgb {
	switch {
	case strings.HasPrefix(v, "+") && v != "+0:00":
		return nClrPos
	case strings.HasPrefix(v, "-") && v != "-0:00":
		return nClrNeg
	}
	return gClrText
}

func buildNormOverviewPDF(o NormOverview, pc overviewPDFContext, withMonths bool) (bytes.Buffer, error) {
	lb, tr, ff, dateLayout := pc.lb, pc.tr, pc.ff, pc.dateLayout
	pdf, y := startOverviewPDF(pc, fmt.Sprintf("%s — %s %d", lb.Title, lb.Norm, o.Year))

	// ── Year cards ───────────────────────────────────────────────────────────
	cards := []overviewCard{
		{lb.NormTime, fmtHM(o.Total.NormMinutes), gClrText},
		{lb.Booked, fmtHM(o.Total.BookedMinutes), gClrText},
		{lb.NetBooked, fmtHM(o.Total.NetBookedMinutes), gClrText},
		{lb.Diff, fmtHMSigned(o.Total.DiffMinutes), diffColor(o.Total.DiffMinutes)},
		{lb.NetDiff, fmtHMSigned(o.Total.NetDiffMinutes), diffColor(o.Total.NetDiffMinutes)},
		{lb.NormToDate, fmtHM(o.NormToDateMinutes), gClrText},
		{lb.BookedToDate, fmtHM(o.BookedToDateMinute), gClrText},
		{lb.DiffToDate, fmtHMSigned(o.DiffToDateMinutes), diffColor(o.DiffToDateMinutes)},
		{lb.Planned, fmtHM(o.PlannedMinutes), gClrText},
		{lb.Days, strconv.Itoa(o.TotalDays), gClrText},
	}
	y = drawOverviewCards(pdf, ff, y, cards)

	// ── Norm basis line ──────────────────────────────────────────────────────
	vacDays := 0.0
	if o.NormMinutesPerDay > 0 {
		vacDays = float64(o.Total.VacationMinutes) / float64(o.NormMinutesPerDay)
	}
	basis := strings.NewReplacer(
		"{hours}", fmtDays(o.HoursPerWeek),
		"{perDay}", fmtHM(o.NormMinutesPerDay),
		"{days}", fmtDays(vacDays),
	).Replace(lb.NormBasis)
	pdf.SetXY(gMargin, y)
	pdf.SetFont(ff, "", 8.5)
	setTxt(pdf, gClrMuted)
	pdf.CellFormat(gBodyW, 5, basis, "", 1, "L", false, 0, "")
	pdf.SetX(gMargin)
	pdf.CellFormat(gBodyW, 5, lb.NetBookedNote+" "+lb.NetDiffNote, "", 1, "L", false, 0, "")
	y = pdf.GetY() + 2

	// ── Month table ──────────────────────────────────────────────────────────
	heads := []string{lb.Month, lb.NormDays, lb.NormTime, lb.Worked, lb.OfWhichTravel, lb.OfWhichDeclarable,
		lb.Kilometres, lb.Sick, lb.Vacation, lb.Booked, lb.NetBooked, lb.Diff, lb.NetDiff, lb.BookedDays, lb.UnbookedNormDays}
	const colMonth = 31.0
	colW := (gBodyW - colMonth) / float64(len(heads)-1)
	widths := make([]float64, len(heads))
	for i := range widths {
		widths[i] = colW
	}
	widths[0] = colMonth
	width := func(i int) float64 { return widths[i] }
	y = drawOverviewTableHeader(pdf, ff, y, heads, widths, 1)

	const rowH = 6.0
	row := func(label string, r normMonthRow, days int, bold, alt bool) {
		style := ""
		if bold {
			style = "B"
		}
		fill := alt || bold
		switch {
		case bold:
			setFill(pdf, gClrTotFill)
		case alt:
			setFill(pdf, gClrAlt)
		}
		setDraw(pdf, rgb{220, 225, 235})
		pdf.SetLineWidth(0.1)
		cells := []string{label, strconv.Itoa(r.NormDays), fmtHM(r.NormMinutes), fmtHM(r.WorkedMinutes),
			fmtHM(r.TravelMinutes), fmtHM(r.TravelDeclarableMinutes), fmtDistance(r.Distance),
			fmtHM(r.SickMinutes), fmtHM(r.VacationMinutes), fmtHM(r.BookedMinutes), fmtHM(r.NetBookedMinutes),
			fmtHMSigned(r.DiffMinutes), fmtHMSigned(r.NetDiffMinutes), strconv.Itoa(days), strconv.Itoa(r.UnbookedNormDays)}
		pdf.SetXY(gMargin, y)
		for i, v := range cells {
			align := "R"
			if i == 0 {
				align = "L"
			}
			setTxt(pdf, gClrText)
			if i == 11 {
				setTxt(pdf, diffColor(r.DiffMinutes))
			}
			if i == 12 {
				setTxt(pdf, diffColor(r.NetDiffMinutes))
			}
			pdf.SetFont(ff, style, 8)
			pdf.CellFormat(width(i), rowH, v, "B", 0, align, fill, 0, "")
		}
		y += rowH
	}
	for i, m := range o.Months {
		row(capitalize(tr.MonthsFull[m.Month-1]), m, m.BookedDays, false, i%2 == 1)
	}
	// Days in the totals row are distinct dates (total_days), not a sum of rows.
	row(lb.Total, o.Total, o.TotalDays, true, false)

	// ── Notes ────────────────────────────────────────────────────────────────
	y += 2
	pdf.SetXY(gMargin, y)
	pdf.SetFont(ff, "", 8)
	setTxt(pdf, gClrMuted)
	pdf.CellFormat(gBodyW, 5, strings.ReplaceAll(lb.DaysNote, "{n}", strconv.Itoa(o.TotalDays)), "", 1, "L", false, 0, "")
	if o.Total.PastUnbookedNormDays > 0 {
		pdf.SetX(gMargin)
		setTxt(pdf, gClrDanger)
		pdf.CellFormat(gBodyW, 5, strings.ReplaceAll(lb.PastUnbooked, "{n}", strconv.Itoa(o.Total.PastUnbookedNormDays)), "", 1, "L", false, 0, "")
	}

	// ── Public holidays on weekdays ──────────────────────────────────────────
	pdf.Ln(3)
	pdf.SetX(gMargin)
	pdf.SetFont(ff, "B", 10)
	setTxt(pdf, gClrText)
	pdf.CellFormat(gBodyW, 6, lb.HolidaysUsed, "", 1, "L", false, 0, "")
	pdf.SetFont(ff, "", 8)
	if len(o.HolidayWeekdays) == 0 {
		pdf.SetX(gMargin)
		setTxt(pdf, gClrMuted)
		pdf.CellFormat(gBodyW, 5, lb.NoHolidays, "", 1, "L", false, 0, "")
	} else {
		// Three columns: "date  weekday · name".
		const cols = 3
		hw := gBodyW / cols
		for i, ds := range o.HolidayWeekdays {
			if i%cols == 0 {
				pdf.SetX(gMargin)
			}
			label := ds
			if d, err := time.Parse("2006-01-02", ds); err == nil {
				label = d.Format(dateLayout) + "  " + tr.DaysFull[(int(d.Weekday())+6)%7]
			}
			if name := o.HolidayNames[ds]; name != "" {
				label += " · " + name
			}
			setTxt(pdf, gClrText)
			ln := 0
			if i%cols == cols-1 || i == len(o.HolidayWeekdays)-1 {
				ln = 1
			}
			pdf.CellFormat(hw, 5, truncStr(label, 60), "", ln, "L", false, 0, "")
		}
	}

	if withMonths {
		for _, m := range o.Months {
			drawNormMonthPage(pdf, pc, o, m)
		}
	}

	var buf bytes.Buffer
	if err := pdf.Output(&buf); err != nil {
		return bytes.Buffer{}, err
	}
	return buf, nil
}

// hmOrBlank is fmtHM, but empty for zero, so a day table shows only what
// was booked.
func hmOrBlank(m int) string {
	if m == 0 {
		return ""
	}
	return fmtHM(m)
}

// drawNormMonthPage adds a page with one month of the Norm overview per
// day (the month detail of the Norm tab) and the month total below it.
func drawNormMonthPage(pdf *gofpdf.Fpdf, pc overviewPDFContext, o NormOverview, m normMonthRow) {
	lb, tr, ff := pc.lb, pc.tr, pc.ff
	const (
		rowH   = 4.8
		bottom = gPageH - 15.0
	)
	month := capitalize(tr.MonthsFull[m.Month-1])
	pdf.AddPage()
	pdf.SetXY(gMargin, gMargin)
	pdf.SetFont(ff, "B", 12)
	setTxt(pdf, gClrText)
	pdf.CellFormat(gBodyW, 7, fmt.Sprintf("%s %d", month, o.Year), "", 1, "L", false, 0, "")
	pdf.SetX(gMargin)
	pdf.SetFont(ff, "", 8.5)
	setTxt(pdf, gClrMuted)
	caption := strings.NewReplacer("{month}", tr.MonthsFull[m.Month-1], "{year}", strconv.Itoa(o.Year)).Replace(lb.MonthCaption)
	pdf.CellFormat(gBodyW, 5, caption, "", 1, "L", false, 0, "")

	heads := []string{lb.Date, lb.NormTime, lb.Worked, lb.OfWhichTravel, lb.OfWhichDeclarable,
		lb.Kilometres, lb.Sick, lb.Vacation, lb.Booked, lb.NetBooked, lb.Diff, lb.NetDiff, lb.Remark}
	const colDate, colRemark = 34.0, 52.0
	colW := (gBodyW - colDate - colRemark) / float64(len(heads)-2)
	widths := make([]float64, len(heads))
	for i := range widths {
		widths[i] = colW
	}
	widths[0], widths[len(widths)-1] = colDate, colRemark
	y := drawOverviewTableHeader(pdf, ff, pdf.GetY()+1, heads, widths, 1, len(heads)-1)

	draw := func(cells []string, diff int, bold, shaded, muted bool) {
		if y+rowH > bottom {
			pdf.AddPage()
			y = drawOverviewTableHeader(pdf, ff, gMargin, heads, widths, 1, len(heads)-1)
		}
		style := ""
		if bold {
			style = "B"
		}
		switch {
		case bold:
			setFill(pdf, gClrTotFill)
		case shaded:
			setFill(pdf, gClrAlt)
		}
		setDraw(pdf, rgb{220, 225, 235})
		pdf.SetLineWidth(0.1)
		pdf.SetXY(gMargin, y)
		for i, v := range cells {
			align := "R"
			if i == 0 || i == len(cells)-1 {
				align = "L"
			}
			clr := gClrText
			if muted {
				clr = gClrMuted
			}
			if i == 10 && v != "" {
				clr = diffColor(diff)
			}
			if i == 11 && v != "" {
				clr = signedColor(v)
			}
			setTxt(pdf, clr)
			pdf.SetFont(ff, style, 7.5)
			if i == len(cells)-1 {
				v = truncStr(v, 40)
			}
			pdf.CellFormat(widths[i], rowH, v, "B", 0, align, bold || shaded, 0, "")
		}
		y += rowH
	}

	for _, d := range m.Days {
		label := d.Date
		if t, err := time.Parse("2006-01-02", d.Date); err == nil {
			wd := []rune(tr.DaysFull[(int(t.Weekday())+6)%7])
			if len(wd) > 2 {
				wd = wd[:2]
			}
			label = t.Format(pc.dateLayout) + "  " + string(wd)
		}
		remark := ""
		switch {
		case d.Holiday:
			remark = lb.Holiday
			if name := o.HolidayNames[d.Date]; name != "" {
				remark = name
			}
		case d.Weekend:
			remark = lb.Weekend
		}
		diff, netDiff := "", ""
		if d.NormDay || d.BookedMinutes > 0 {
			diff = fmtHMSigned(d.DiffMinutes)
			netDiff = fmtHMSigned(d.NetDiffMinutes)
		}
		km := ""
		if d.Distance != 0 {
			km = fmtDistance(d.Distance)
		}
		draw([]string{label, hmOrBlank(d.NormMinutes), hmOrBlank(d.WorkedMinutes), hmOrBlank(d.TravelMinutes),
			hmOrBlank(d.TravelDeclarableMinutes), km, hmOrBlank(d.SickMinutes), hmOrBlank(d.VacationMinutes),
			hmOrBlank(d.BookedMinutes), hmOrBlank(d.NetBookedMinutes), diff, netDiff, remark}, d.DiffMinutes, false, d.Weekend || d.Holiday, d.Planned)
	}
	draw([]string{lb.Total, fmtHM(m.NormMinutes), fmtHM(m.WorkedMinutes), fmtHM(m.TravelMinutes),
		fmtHM(m.TravelDeclarableMinutes), fmtDistance(m.Distance), fmtHM(m.SickMinutes), fmtHM(m.VacationMinutes),
		fmtHM(m.BookedMinutes), fmtHM(m.NetBookedMinutes), fmtHMSigned(m.DiffMinutes), fmtHMSigned(m.NetDiffMinutes), ""}, m.DiffMinutes, true, false, false)
}

// GetOverviewTravelPDF renders the Travel overview (GET /overview/travel) of
// one user's year as a landscape A4 PDF: travel per direction, month,
// customer and route, each with entries, days, total / own / declarable time
// and kilometres.
// Route: GET /api/v1/time-entries/overview/travel/pdf
// Query params: year, user_id (admins / time-tracking viewers), lang, font.
func GetOverviewTravelPDF(c *gin.Context) {
	sc, status, msg := loadOverviewScope(c)
	if status != 0 {
		c.JSON(status, gin.H{"error": msg})
		return
	}
	o := buildTravelOverview(sc)
	// ?months=1 adds a page per month with travel, listing its days.
	withMonths := c.Query("months") == "1" || c.Query("months") == "true"
	buf, err := buildTravelOverviewPDF(o, loadOverviewPDFContext(c, sc), withMonths)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "pdf generation failed"})
		return
	}
	sendPDF(c, fmt.Sprintf("travel-overview-%d.pdf", o.Year), buf)
}

func buildTravelOverviewPDF(o TravelOverview, pc overviewPDFContext, withMonths bool) (bytes.Buffer, error) {
	lb, tr, ff := pc.lb, pc.tr, pc.ff
	pdf, y := startOverviewPDF(pc, fmt.Sprintf("%s — %s %d", lb.Title, lb.Travel, o.Year))

	const (
		rowH      = 6.0
		bottom    = gPageH - 15.0 // auto page break margin of newLandscapePDF
		valueW    = 26.0
		valueCols = 6
	)
	valueHeads := []string{lb.Entries, lb.Days, lb.TotalTime, lb.OwnTime, lb.Declarable, lb.DistanceKm}
	values := func(a travelAcc, days int) []string {
		return []string{strconv.Itoa(a.Entries), strconv.Itoa(days), fmtHM(a.TotalMinutes),
			fmtHM(a.OwnMinutes), fmtHM(a.DeclarableMinutes), fmtDistance(a.Distance)}
	}

	y = drawOdometerSection(pdf, pc, o, y)

	// Travel time of the year next to the booked and net booked time.
	y = drawOverviewCards(pdf, ff, y, []overviewCard{
		{lb.TotalTime, fmtHM(o.Total.TotalMinutes), gClrText},
		{lb.OwnTime, fmtHM(o.Total.OwnMinutes), gClrText},
		{lb.Declarable, fmtHM(o.Total.DeclarableMinutes), gClrText},
		{lb.Booked, fmtHM(o.Net.BookedMinutes), gClrText},
		{lb.NetBooked, fmtHM(o.Net.NetBookedMinutes), gClrText},
		{lb.NetDiff, fmtHMSigned(o.Net.NetDiffMinutes), diffColor(o.Net.NetDiffMinutes)},
	})
	pdf.SetXY(gMargin, y-1)
	pdf.SetFont(ff, "", 8.5)
	setTxt(pdf, gClrMuted)
	pdf.CellFormat(gBodyW, 5, lb.NetBookedNote+" "+lb.NetDiffNote, "", 1, "L", false, 0, "")
	y = pdf.GetY() + 1

	if o.WithoutDistance > 0 {
		pdf.SetXY(gMargin, y)
		pdf.SetFont(ff, "", 8.5)
		setTxt(pdf, gClrDanger)
		pdf.CellFormat(gBodyW, 5, strings.ReplaceAll(lb.NoDistanceWarning, "{n}", strconv.Itoa(o.WithoutDistance)), "", 1, "L", false, 0, "")
		y = pdf.GetY() + 1
	}

	// table draws one titled table. labelHeads/labelW are the left-aligned
	// label columns; the value columns (plus any extraHeads, whose cells end
	// each row) share what is left of the page width. A row that does not
	// fit starts a new page and repeats the header.
	table := func(title string, labelHeads []string, labelW []float64, rows [][]string, total []string, empty string, extraHeads ...string) {
		heads := append(append(append([]string{}, labelHeads...), valueHeads...), extraHeads...)
		widths := append([]float64{}, labelW...)
		rest := gBodyW
		for _, w := range labelW {
			rest -= w
		}
		nValues := valueCols + len(extraHeads)
		for i := 0; i < nValues; i++ {
			widths = append(widths, rest/float64(nValues))
		}
		// Keep the title with the header and at least one row.
		if y+7+12+rowH > bottom {
			pdf.AddPage()
			y = gMargin
		}
		pdf.SetXY(gMargin, y+2)
		pdf.SetFont(ff, "B", 10)
		setTxt(pdf, gClrText)
		pdf.CellFormat(gBodyW, 6, title, "", 1, "L", false, 0, "")
		y = pdf.GetY()
		y = drawOverviewTableHeader(pdf, ff, y, heads, widths, len(labelHeads))

		draw := func(cells []string, bold, alt bool) {
			if y+rowH > bottom {
				pdf.AddPage()
				y = drawOverviewTableHeader(pdf, ff, gMargin, heads, widths, len(labelHeads))
			}
			style := ""
			if bold {
				style = "B"
				setFill(pdf, gClrTotFill)
			} else if alt {
				setFill(pdf, gClrAlt)
			}
			setDraw(pdf, rgb{220, 225, 235})
			pdf.SetLineWidth(0.1)
			pdf.SetFont(ff, style, 8)
			setTxt(pdf, gClrText)
			pdf.SetXY(gMargin, y)
			for i, v := range cells {
				align := "R"
				if i < len(labelHeads) {
					align = "L"
					v = truncStr(v, int(widths[i]/1.6))
				}
				setTxt(pdf, gClrText)
				if heads[i] == lb.NetDiff {
					setTxt(pdf, signedColor(v))
				}
				pdf.CellFormat(widths[i], rowH, v, "B", 0, align, bold || alt, 0, "")
			}
			y += rowH
		}
		if len(rows) == 0 {
			pdf.SetXY(gMargin, y)
			pdf.SetFont(ff, "", 8)
			setTxt(pdf, gClrMuted)
			pdf.CellFormat(gBodyW, rowH, empty, "B", 1, "L", false, 0, "")
			y += rowH
		}
		for i, r := range rows {
			draw(r, false, i%2 == 1)
		}
		if total != nil {
			draw(total, true, false)
		}
		y += 3
	}

	// Totals use total_days: days are distinct dates, never a sum of rows.
	totalRow := append([]string{lb.Total}, values(o.Total, o.TotalDays)...)

	table(lb.TravelByDirection, []string{lb.Direction}, []float64{60}, [][]string{
		append([]string{lb.DirOut}, values(o.Out, o.Out.Days)...),
		append([]string{lb.DirBack}, values(o.Back, o.Back.Days)...),
		append([]string{lb.DirNone}, values(o.NoDirection, o.NoDirection.Days)...),
	}, totalRow, "")

	// The month table also shows the net booked time and net difference of
	// each month (all booked time, from the Norm overview).
	netCells := func(n travelNet) []string {
		return []string{fmtHM(n.NetBookedMinutes), fmtHMSigned(n.NetDiffMinutes)}
	}
	var months [][]string
	for _, m := range o.Months {
		row := append([]string{capitalize(tr.MonthsFull[m.Month-1])}, values(m.travelAcc, m.Days)...)
		months = append(months, append(row, netCells(m.travelNet)...))
	}
	table(lb.TravelByMonth, []string{lb.Month}, []float64{60}, months, append(append([]string{}, totalRow...), netCells(o.Net)...), "", lb.NetBooked, lb.NetDiff)

	var customers [][]string
	for _, r := range o.ByCustomer {
		name := r.Customer
		if name == "" {
			name = lb.NoCustomer
		}
		customers = append(customers, append([]string{name}, values(r.travelAcc, r.Days)...))
	}
	table(lb.TravelByCustomer, []string{lb.Customer}, []float64{60}, customers, nil, lb.NoTravel)

	var routes [][]string
	for _, r := range o.ByRoute {
		routes = append(routes, append([]string{r.Route, r.Customer}, values(r.travelAcc, r.Days)...))
	}
	table(lb.TravelByRoute, []string{lb.Route, lb.Customer}, []float64{75, 45}, routes, nil, lb.NoTravel)

	// Days note under the last table.
	if y+5 > bottom {
		pdf.AddPage()
		y = gMargin
	}
	pdf.SetXY(gMargin, y)
	pdf.SetFont(ff, "", 8)
	setTxt(pdf, gClrMuted)
	pdf.CellFormat(gBodyW, 5, strings.ReplaceAll(lb.DaysNote, "{n}", strconv.Itoa(o.TotalDays)), "", 1, "L", false, 0, "")

	if withMonths {
		for _, m := range o.Months {
			// A month without travel or kilometres would be an empty page.
			if len(m.PerDay) > 0 {
				drawTravelMonthPage(pdf, pc, o.Year, m)
			}
		}
	}

	var buf bytes.Buffer
	if err := pdf.Output(&buf); err != nil {
		return bytes.Buffer{}, err
	}
	return buf, nil
}

// travelDayRoutes lists each route of a travel day once, with its
// directions: "Route (Outbound, Return)"; the same text as the month view of
// the Travel tab.
func travelDayRoutes(lb overviewPDFLabels, routes []travelDayRoute) string {
	var order []string
	dirs := map[string][]string{}
	for _, r := range routes {
		if _, ok := dirs[r.Route]; !ok {
			order = append(order, r.Route)
			dirs[r.Route] = nil
		}
		switch r.Direction {
		case "out":
			dirs[r.Route] = append(dirs[r.Route], lb.DirOut)
		case "back":
			dirs[r.Route] = append(dirs[r.Route], lb.DirBack)
		}
	}
	parts := make([]string, 0, len(order))
	for _, route := range order {
		if d := dirs[route]; len(d) > 0 {
			parts = append(parts, route+" ("+strings.Join(d, ", ")+")")
		} else {
			parts = append(parts, route)
		}
	}
	return strings.Join(parts, "; ")
}

// drawTravelMonthPage adds a page with the days of one month that have
// travel or kilometres (the month view of the Travel tab) and the month
// total, with each day's net booked time and net difference.
func drawTravelMonthPage(pdf *gofpdf.Fpdf, pc overviewPDFContext, year int, m travelMonthRow) {
	lb, tr, ff := pc.lb, pc.tr, pc.ff
	const (
		rowH   = 5.2
		bottom = gPageH - 15.0
	)
	pdf.AddPage()
	pdf.SetXY(gMargin, gMargin)
	pdf.SetFont(ff, "B", 12)
	setTxt(pdf, gClrText)
	pdf.CellFormat(gBodyW, 7, fmt.Sprintf("%s %d", capitalize(tr.MonthsFull[m.Month-1]), year), "", 1, "L", false, 0, "")
	pdf.SetX(gMargin)
	pdf.SetFont(ff, "", 8.5)
	setTxt(pdf, gClrMuted)
	caption := strings.NewReplacer("{month}", tr.MonthsFull[m.Month-1], "{year}", strconv.Itoa(year)).Replace(lb.TravelMonthCaption)
	pdf.CellFormat(gBodyW, 5, caption, "", 1, "L", false, 0, "")

	heads := []string{lb.Date, lb.Route, lb.Customer, lb.Entries, lb.TotalTime, lb.OwnTime, lb.Declarable, lb.DistanceKm, lb.NetBooked, lb.NetDiff}
	const colDate, colRoute, colCust = 30.0, 74.0, 40.0
	colW := (gBodyW - colDate - colRoute - colCust) / float64(len(heads)-3)
	widths := []float64{colDate, colRoute, colCust, colW, colW, colW, colW, colW, colW, colW}
	y := drawOverviewTableHeader(pdf, ff, pdf.GetY()+1, heads, widths, 3)

	// fit shortens a text cell to its column, with an ellipsis.
	fit := func(s string, w float64) string {
		if pdf.GetStringWidth(s) <= w-2 {
			return s
		}
		r := []rune(s)
		for len(r) > 0 && pdf.GetStringWidth(string(r)+"…") > w-2 {
			r = r[:len(r)-1]
		}
		return string(r) + "…"
	}
	draw := func(cells []string, bold, alt bool) {
		if y+rowH > bottom {
			pdf.AddPage()
			y = drawOverviewTableHeader(pdf, ff, gMargin, heads, widths, 3)
		}
		style := ""
		if bold {
			style = "B"
		}
		switch {
		case bold:
			setFill(pdf, gClrTotFill)
		case alt:
			setFill(pdf, gClrAlt)
		}
		setDraw(pdf, rgb{220, 225, 235})
		pdf.SetLineWidth(0.1)
		pdf.SetXY(gMargin, y)
		pdf.SetFont(ff, style, 7.5)
		setTxt(pdf, gClrText)
		for i, v := range cells {
			align := "R"
			if i < 3 {
				align = "L"
				v = fit(v, widths[i])
			}
			setTxt(pdf, gClrText)
			if i == len(cells)-1 {
				setTxt(pdf, signedColor(v))
			}
			pdf.CellFormat(widths[i], rowH, v, "B", 0, align, bold || alt, 0, "")
		}
		y += rowH
	}

	// The totals of the net columns add up the days on this page (the travel
	// days), not the whole month: the month is in the year table.
	netShown, netDiffShown := 0, 0
	for i, d := range m.PerDay {
		netShown += d.NetBookedMinutes
		netDiffShown += d.NetDiffMinutes
		label := d.Date
		if t, err := time.Parse("2006-01-02", d.Date); err == nil {
			wd := []rune(tr.DaysFull[(int(t.Weekday())+6)%7])
			if len(wd) > 2 {
				wd = wd[:2]
			}
			label = t.Format(pc.dateLayout) + "  " + string(wd)
		}
		entries := ""
		if d.Entries > 0 {
			entries = strconv.Itoa(d.Entries)
		}
		km := ""
		if d.Distance != 0 {
			km = fmtDistance(d.Distance)
		}
		draw([]string{label, travelDayRoutes(lb, d.Routes), strings.Join(d.Customers, ", "), entries,
			hmOrBlank(d.TotalMinutes), hmOrBlank(d.OwnMinutes), hmOrBlank(d.DeclarableMinutes), km,
			hmOrBlank(d.NetBookedMinutes), fmtHMSigned(d.NetDiffMinutes)}, false, i%2 == 1)
	}
	draw([]string{lb.Total, "", "", strconv.Itoa(m.Entries), fmtHM(m.TotalMinutes), fmtHM(m.OwnMinutes),
		fmtHM(m.DeclarableMinutes), fmtDistance(m.Distance),
		fmtHM(netShown), fmtHMSigned(netDiffShown)}, true, false)
}
