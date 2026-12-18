package handlers

import (
	"bytes"
	"net/http"
	"os"
	"strings"
	"testing"

	"github.com/jung-kurt/gofpdf"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"github.com/tonk/warmdesk/database"
	"github.com/tonk/warmdesk/middleware"
	"github.com/tonk/warmdesk/models"
)

// renderOdometer draws only the odometer section with a core font and no
// compression, so the PDF text can be searched.
func renderOdometer(t *testing.T, o TravelOverview, unit string) string {
	t.Helper()
	pdf := gofpdf.New("L", "mm", "A4", "")
	pdf.SetCompression(false)
	pdf.AddPage()
	pc := overviewPDFContext{lb: overviewPDFLabelsFromLang("en").forUnit(unit), ff: "Helvetica"}
	drawOdometerSection(pdf, pc, o, 20)
	var buf bytes.Buffer
	require.NoError(t, pdf.Output(&buf))
	// PDF string literals escape parentheses: "Business \\(km\\)".
	return strings.NewReplacer(`\(`, "(", `\)`, ")").Replace(buf.String())
}

func TestTravelPDFOdometerSection(t *testing.T) {
	start, end, total, private := 12000.0, 31500.0, 19500.0, 4300.5
	o := TravelOverview{OdometerStart: &start, OdometerEnd: &end, TotalKm: &total, BusinessKm: 15199.5, PrivateKm: &private}

	km := renderOdometer(t, o, "km")
	for _, want := range []string{
		"Business and private kilometres", "Odometer on 1 January", "Odometer on 31 December",
		"Driven in total (km)", "Business (km)", "Private (km)",
		"12000", "31500", "19500", "15199.5", "4300.5",
	} {
		assert.Contains(t, km, want)
	}
	assert.NotContains(t, km, "exceed the odometer difference")

	mi := renderOdometer(t, o, "mi")
	assert.Contains(t, mi, "Business and private miles")
	assert.Contains(t, mi, "Business (mi)")
	assert.NotContains(t, mi, "(km)")

	t.Run("negative private distance is flagged", func(t *testing.T) {
		neg := -250.0
		o := o
		o.PrivateKm = &neg
		assert.Contains(t, renderOdometer(t, o, "km"), "The business kilometres exceed the odometer difference")
		assert.Contains(t, renderOdometer(t, o, "mi"), "The business miles exceed the odometer difference")
	})

	t.Run("missing readings still render", func(t *testing.T) {
		out := renderOdometer(t, TravelOverview{BusinessKm: 80}, "km")
		assert.Contains(t, out, "Odometer on 1 January")
		assert.Contains(t, out, "80")
	})
}

// The full Travel PDF renders with odometer readings in every language and
// both units; NORM_PDF_OUT=/some/prefix writes them out for a visual check.
func TestOverviewTravelPDFWithOdometer(t *testing.T) {
	f := setupOverview(t)
	defer f.cleanup()

	f.add(t, models.TimeEntry{CustomerID: &f.acme.ID, ProjectID: &f.travel.ID, Date: day("2026-03-02"), Minutes: 90, Description: "Cursus - Utrecht - Heen", Distance: fp(80)})
	start, end := 12000.0, 31500.0
	require.NoError(t, database.DB.Create(&models.TimeNormYear{UserID: f.user.ID, Year: 2026, OdometerStart: &start, OdometerEnd: &end}).Error)

	for _, lang := range []string{"en", "nl", "is"} {
		for _, unit := range []string{"km", "miles"} {
			c, w := ginTestContext(t, http.MethodGet, "/x?year=2026&lang="+lang+"&distance_unit="+unit, "")
			c.Set(middleware.ContextUserID, f.user.ID)
			c.Set(middleware.ContextGlobalRole, "member")
			GetOverviewTravelPDF(c)
			require.Equal(t, http.StatusOK, w.Code, lang+"/"+unit)
			require.True(t, bytes.HasPrefix(w.Body.Bytes(), []byte("%PDF")))
			if os.Getenv("NORM_PDF_OUT") != "" {
				require.NoError(t, os.WriteFile(os.Getenv("NORM_PDF_OUT")+"-odometer-"+lang+"-"+unit+".pdf", w.Body.Bytes(), 0o644))
			}
		}
	}
}
