package handlers

import (
	"crypto/subtle"
	"errors"
	"io"
	"net/http"

	"github.com/gin-gonic/gin"
	"github.com/tonk/warmdesk/models"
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

// webhookSignatureOK checks a Gitea/GitHub HMAC signature. A hook with its
// own Secret (created or regenerated since v0.57.0) requires a valid
// signature made with that secret. Older hooks have none: for them a
// signature is optional and, when sent, is checked against the URL token as
// before — regenerating such a hook gives it a secret.
func webhookSignatureOK(hook models.ProjectWebhook, urlToken string, body []byte, sig string, verify func(secret string, body []byte, sig string) bool) bool {
	if hook.Secret != "" {
		return sig != "" && verify(hook.Secret, body, sig)
	}
	return verify(urlToken, body, sig)
}

// gitlabTokenOK checks GitLab's X-Gitlab-Token header the same way:
// required and equal to the Secret when the hook has one, otherwise optional
// and compared with the URL token.
func gitlabTokenOK(hook models.ProjectWebhook, urlToken, header string) bool {
	if hook.Secret != "" {
		return header != "" && subtle.ConstantTimeCompare([]byte(header), []byte(hook.Secret)) == 1
	}
	return header == "" || subtle.ConstantTimeCompare([]byte(header), []byte(urlToken)) == 1
}
