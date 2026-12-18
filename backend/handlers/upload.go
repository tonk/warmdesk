package handlers

import (
	"fmt"
	"log"
	"net/http"
	"os"
	"path/filepath"
	"strings"

	"github.com/gabriel-vasile/mimetype"
	"github.com/gin-gonic/gin"
	"github.com/tonk/warmdesk/database"
	"github.com/tonk/warmdesk/models"
)

var allowedImageTypes = map[string]bool{
	"image/jpeg":    true,
	"image/png":     true,
	"image/gif":     true,
	"image/webp":    true,
	"image/svg+xml": true,
}

// UploadImage POST /api/v1/upload/image
// Accepts a multipart image file and returns its public URL.
// Used for user avatars, customer logos, and company branding.
func UploadImage(c *gin.Context) {
	fh, err := c.FormFile("file")
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "no file provided"})
		return
	}

	// Validate file content against magic bytes — the client-supplied Content-Type
	// header is ignored, matching the convention used for attachments.
	f, err := fh.Open()
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "failed to read file"})
		return
	}
	detected, err := mimetype.DetectReader(f)
	f.Close()
	if err != nil || !allowedImageTypes[detected.String()] {
		got := "unknown"
		if err == nil {
			got = detected.String()
		}
		log.Printf("upload: rejected %q (%d bytes): detected %s", fh.Filename, fh.Size, got)
		c.JSON(http.StatusBadRequest, gin.H{"error": "file must be an image (jpeg, png, gif, webp, svg), got " + got})
		return
	}
	mimeType := detected.String()

	maxMB := int64(25)
	if attachmentCfg != nil && attachmentCfg.MaxUploadMB > 0 {
		maxMB = attachmentCfg.MaxUploadMB
	}

	if fh.Size > maxMB*1024*1024 {
		c.JSON(http.StatusRequestEntityTooLarge, gin.H{"error": fmt.Sprintf("image too large (max %d MB)", maxMB)})
		return
	}

	uploadDir := "./uploads"
	if attachmentCfg != nil && attachmentCfg.UploadDir != "" {
		uploadDir = attachmentCfg.UploadDir
	}
	if err := os.MkdirAll(uploadDir, 0755); err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to create upload dir"})
		return
	}

	ext := filepath.Ext(fh.Filename)
	if ext == "" {
		// Derive extension from MIME type
		switch mimeType {
		case "image/jpeg":
			ext = ".jpg"
		case "image/png":
			ext = ".png"
		case "image/gif":
			ext = ".gif"
		case "image/webp":
			ext = ".webp"
		case "image/svg+xml":
			ext = ".svg"
		}
	}

	storedName := randomHex(16) + ext
	dest := filepath.Join(uploadDir, storedName)
	if err := c.SaveUploadedFile(fh, dest); err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to save file"})
		return
	}

	c.JSON(http.StatusOK, gin.H{"url": "/uploads/" + storedName})
}

// isValidAvatarURL reports whether url is acceptable as an avatar/logo value —
// either a local upload path or a fully-qualified http(s) URL. An empty
// string is valid (it means "no avatar").
func isValidAvatarURL(url string) bool {
	if url == "" {
		return true
	}
	lower := strings.ToLower(url)
	return strings.HasPrefix(url, "/uploads/") ||
		strings.HasPrefix(lower, "http://") ||
		strings.HasPrefix(lower, "https://")
}

// deleteOldUpload removes the file behind a previous /uploads/... URL when it's
// being replaced by a different one (or cleared), so avatars/logos don't pile up
// as orphaned files every time they're changed. No-op for empty, unchanged, or
// non-local (external) URLs.
func deleteOldUpload(oldURL, newURL string) {
	if oldURL == "" || oldURL == newURL || !strings.HasPrefix(oldURL, "/uploads/") {
		return
	}
	uploadDir := "./uploads"
	if attachmentCfg != nil && attachmentCfg.UploadDir != "" {
		uploadDir = attachmentCfg.UploadDir
	}
	name := filepath.Base(oldURL)
	_ = os.Remove(filepath.Join(uploadDir, name))
}

// uploadsCSP is sent with every /uploads/ response. These files are user
// supplied (SVG included) and served from the app origin; "sandbox" without
// allow-scripts makes a browser that opens one directly treat it as an opaque
// origin with scripts disabled, so a crafted SVG cannot run code with the
// user's session. Rendering through <img> is unaffected.
const uploadsCSP = "default-src 'none'; img-src data:; style-src 'unsafe-inline'; sandbox"

// ServeUploads returns the handler for GET/HEAD /uploads/*filepath: the
// unauthenticated files referenced by URL (avatars, customer/company logos,
// group/project avatars). Attachments share the upload directory but must only
// be fetched through DownloadAttachment, which checks access — so a file that
// is an attachment is answered with 404 here, as are directories and anything
// that is not a plain file name.
func ServeUploads(uploadDir string) gin.HandlerFunc {
	return func(c *gin.Context) {
		name := strings.TrimPrefix(c.Param("filepath"), "/")
		if name == "" || name != filepath.Base(name) || strings.HasPrefix(name, ".") || strings.Contains(name, `\`) {
			c.Status(http.StatusNotFound)
			return
		}

		var attachments int64
		if err := database.DB.Model(&models.Attachment{}).Where("stored_name = ?", name).Count(&attachments).Error; err != nil {
			c.Status(http.StatusServiceUnavailable)
			return
		}
		if attachments > 0 {
			c.Status(http.StatusNotFound)
			return
		}

		path := filepath.Join(uploadDir, name)
		info, err := os.Stat(path)
		if err != nil || !info.Mode().IsRegular() {
			c.Status(http.StatusNotFound)
			return
		}

		c.Header("Content-Security-Policy", uploadsCSP)
		c.Header("X-Content-Type-Options", "nosniff")
		c.File(path)
	}
}
