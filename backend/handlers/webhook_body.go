package handlers

import (
	"errors"
	"io"
	"net/http"

	"github.com/gin-gonic/gin"
)

// maxWebhookBodyBytes caps a webhook payload. Push and issue events are a few
// kilobytes (GitHub lists at most 20 commits per push); without a cap anyone
// holding a webhook URL could make the server buffer an unbounded body.
const maxWebhookBodyBytes = 5 << 20

// readWebhookBody reads the request body up to maxWebhookBodyBytes. On
// failure it has already answered (413 when too large, 400 otherwise).
func readWebhookBody(c *gin.Context) ([]byte, bool) {
	body, err := io.ReadAll(http.MaxBytesReader(c.Writer, c.Request.Body, maxWebhookBodyBytes))
	if err != nil {
		var tooLarge *http.MaxBytesError
		if errors.As(err, &tooLarge) {
			c.JSON(http.StatusRequestEntityTooLarge, gin.H{"error": "payload too large"})
		} else {
			c.JSON(http.StatusBadRequest, gin.H{"error": "failed to read body"})
		}
		return nil, false
	}
	return body, true
}
