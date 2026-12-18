package handlers

import (
	"bytes"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/jung-kurt/gofpdf"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"github.com/tonk/warmdesk/database"
	"github.com/tonk/warmdesk/middleware"
	"github.com/tonk/warmdesk/models"
	"github.com/tonk/warmdesk/testutil"
)

// "Auto (UI language)" sends lang=auto; it must resolve to the user's locale,
// not fall through to English.
func TestPDFLang(t *testing.T) {
	db, cleanup := testutil.SetupTestDB()
	prev := database.DB
	database.DB = db
	t.Cleanup(func() { database.DB = prev; cleanup() })

	u := models.User{Username: "nl", Email: "nl@example.com", PasswordHash: "x", Locale: "nl"}
	require.NoError(t, db.Create(&u).Error)

	ctx := func(query string, userID uint) string {
		c, _ := newAuthTestContext(httptest.NewRequest(http.MethodGet, "/x"+query, nil))
		if userID != 0 {
			c.Set(middleware.ContextUserID, userID)
		}
		return pdfLang(c)
	}
	assert.Equal(t, "de", ctx("?lang=de", u.ID), "explicit language wins")
	assert.Equal(t, "nl", ctx("?lang=auto", u.ID), "auto = the user's locale")
	assert.Equal(t, "nl", ctx("", u.ID), "missing = the user's locale")
	assert.Equal(t, "en", ctx("?lang=auto", 0), "no user: system default (en)")

	assert.Equal(t, "Pagina", pdfI18nFromLang(ctx("?lang=auto", u.ID)).Page)
	assert.Equal(t, "Afstand (km)", overviewPDFLabelsFromLang(ctx("?lang=auto", u.ID)).forUnit("km").DistanceKm)
}

func TestGridFooterPageNumbersOption(t *testing.T) {
	render := func(show bool) string {
		pdf := gofpdf.New("L", "mm", "A4", "")
		pdf.SetCompression(false)
		pdf.AliasNbPages("")
		setGridFooter(pdf, "Helvetica", "Acme", "Week 1", pdfI18nFromLang("en"), show)
		pdf.AddPage()
		var buf bytes.Buffer
		require.NoError(t, pdf.Output(&buf))
		return buf.String()
	}
	assert.Contains(t, render(true), "Page 1 / 1")
	assert.NotContains(t, render(false), "Page 1")
	assert.Contains(t, render(false), "Acme")
}

func TestOverviewDistanceUnit(t *testing.T) {
	assert.Equal(t, "km", overviewDistanceUnit("", ""))
	assert.Equal(t, "km", overviewDistanceUnit("", "km"))
	assert.Equal(t, "mi", overviewDistanceUnit("", "miles"))
	assert.Equal(t, "mi", overviewDistanceUnit("miles", "km"), "the export option wins")
	assert.Equal(t, "km", overviewDistanceUnit("km", "miles"))

	for lang, lb := range overviewPDFTranslations {
		assert.Contains(t, lb.DistanceKm, "{unit}", lang)
		km, mi := lb.forUnit("km"), lb.forUnit("mi")
		assert.NotContains(t, km.DistanceKm, "{unit}", lang)
		assert.Contains(t, km.DistanceKm, "(km)", lang)
		assert.Contains(t, mi.DistanceKm, "(mi)", lang)
		assert.Equal(t, lb.Kilometres, km.Kilometres, lang)
		assert.Equal(t, lb.Miles, mi.Kilometres, lang)
	}
}
