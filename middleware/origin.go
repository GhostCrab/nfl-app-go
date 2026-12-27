package middleware

import "net/http"

// SiteOrigin is the site's public address as this request reached it, such as
// https://club.example, for links that leave the site. Only behind the proxy
// does it trust X-Forwarded-Proto, which any other caller could set.
func SiteOrigin(r *http.Request, behindProxy bool) string {
	scheme := "http"
	if r.TLS != nil || (behindProxy && r.Header.Get("X-Forwarded-Proto") == "https") {
		scheme = "https"
	}
	return scheme + "://" + r.Host
}
