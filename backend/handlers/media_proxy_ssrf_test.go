package handlers

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestSafeDialContextRefusesInternalTargets(t *testing.T) {
	for _, addr := range []string{
		"127.0.0.1:80",
		"localhost:80",
		"169.254.169.254:80",
		"10.0.0.1:443",
		"192.168.1.1:80",
		"[::1]:80",
	} {
		_, err := safeDialContext(context.Background(), "tcp", addr)
		assert.Error(t, err, addr)
	}
}

// A redirect to an internal address must fail at dial time instead of being
// followed. The test server itself is on loopback, so the client must refuse
// to connect to it at all — which is exactly what a redirect hop to an
// internal host would hit.
func TestMediaProxyClientDoesNotReachLoopback(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
	}))
	defer srv.Close()

	resp, err := mediaProxyClient.Get(srv.URL)
	if resp != nil {
		resp.Body.Close()
	}
	assert.Error(t, err)
}

func TestMediaProxyClientRedirectPolicy(t *testing.T) {
	req := httptest.NewRequest(http.MethodGet, "ftp://example.com/x", nil)
	assert.Error(t, mediaProxyClient.CheckRedirect(req, nil))

	req = httptest.NewRequest(http.MethodGet, "https://example.com/x", nil)
	assert.NoError(t, mediaProxyClient.CheckRedirect(req, nil))
	assert.Error(t, mediaProxyClient.CheckRedirect(req, make([]*http.Request, 5)))
}
