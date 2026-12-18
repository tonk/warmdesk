package handlers

import (
	"strings"

	"github.com/gin-gonic/gin"
	"github.com/tonk/warmdesk/database"
	"github.com/tonk/warmdesk/middleware"
	"github.com/tonk/warmdesk/models"
)

// pdfLang returns the language for a PDF/XLSX export: the ?lang= parameter,
// or — when it is empty or "auto" (the "Auto (UI language)" export option) —
// the requesting user's own locale, then the system default locale, then
// English. Without this, "auto" matched no translation table and every such
// export came out in English.
func pdfLang(c *gin.Context) string {
	lang := strings.TrimSpace(c.Query("lang"))
	if lang != "" && !strings.EqualFold(lang, "auto") {
		return lang
	}
	if uid := middleware.GetUserID(c); uid != 0 {
		var u models.User
		if err := database.DB.Select("locale").First(&u, uid).Error; err == nil && u.Locale != "" {
			return u.Locale
		}
	}
	if def := loadAllSettings()[settingDefaultLocale]; def != "" {
		return def
	}
	return "en"
}
