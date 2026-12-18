package handlers

import (
	"net"
	"net/url"
	"strings"

	"github.com/gin-gonic/gin"
	"github.com/tonk/warmdesk/middleware"
)

// allowedOriginHosts holds the host[:port] of every allowed_origins entry, so
// a request's Host header can be checked against the configured origins.
var allowedOriginHosts = map[string]bool{}

// allowedOriginsList holds the allowed_origins entries themselves (scheme://host).
var allowedOriginsList []string

// SetAllowedOrigins records the hosts of allowed_origins (called by the router).
func SetAllowedOrigins(origins string) {
	hosts := map[string]bool{}
	var list []string
	for _, o := range strings.Split(origins, ",") {
		if o = strings.TrimRight(strings.TrimSpace(o), "/"); o != "" && o != "*" {
			list = append(list, o)
		}
	}
	for o := range middleware.ParseOrigins(origins) {
		if u, err := url.Parse(o); err == nil && u.Host != "" {
			hosts[strings.ToLower(u.Host)] = true
		}
	}
	allowedOriginHosts, allowedOriginsList = hosts, list
}

// trustedBaseURL returns the base URL for links in mail that an anonymous
// request triggers (password reset). The Host header is chosen by the client,
// so without base_url anyone could have a reset mail sent whose link points at
// their own server, and collect the token when the victim clicks it. The Host
// is therefore only used when it is one of allowed_origins or a loopback name;
// otherwise ok is false and no link must be sent.
func trustedBaseURL(c *gin.Context) (base string, ok bool) {
	if configuredBaseURL != "" {
		return strings.TrimRight(configuredBaseURL, "/"), true
	}
	host := strings.ToLower(c.Request.Host)
	if host == "" {
		return "", false
	}
	if allowedOriginHosts[host] || isLoopbackHost(host) {
		return baseURL(c), true
	}
	return "", false
}

// isLoopbackHost reports whether host (with or without port) is localhost or
// a loopback address.
func isLoopbackHost(host string) bool {
	if h, _, err := net.SplitHostPort(host); err == nil {
		host = h
	}
	host = strings.Trim(host, "[]")
	if host == "localhost" {
		return true
	}
	ip := net.ParseIP(host)
	return ip != nil && ip.IsLoopback()
}
