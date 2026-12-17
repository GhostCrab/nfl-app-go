package agentauth

import (
	"crypto/rand"
	"encoding/json"
	"errors"
	"net"
	"net/http"
	"net/url"
	"slices"
	"strings"
	"unicode/utf8"
)

const (
	maxRedirectURIs   = 10
	maxRedirectURILen = 2000
	maxClientNameLen  = 80 // runes
)

type registrationRequest struct {
	RedirectURIs []string `json:"redirect_uris"`
	ClientName   string   `json:"client_name"`
	GrantTypes   []string `json:"grant_types"`
}

type registrationResponse struct {
	ClientID                string   `json:"client_id"`
	ClientIDIssuedAt        int64    `json:"client_id_issued_at"`
	ClientName              string   `json:"client_name"`
	RedirectURIs            []string `json:"redirect_uris"`
	GrantTypes              []string `json:"grant_types"`
	ResponseTypes           []string `json:"response_types"`
	TokenEndpointAuthMethod string   `json:"token_endpoint_auth_method"`
}

// register is dynamic client registration (RFC 7591). Every agent host is a
// public client: it gets a client ID and no secret, and proves itself at the
// token endpoint with PKCE.
func (s *Server) register(w http.ResponseWriter, r *http.Request) {
	if allowCORS(w, r) {
		return
	}
	var req registrationRequest
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 64<<10)).Decode(&req); err != nil {
		writeJSON(w, http.StatusBadRequest, oauthError{"invalid_client_metadata", "the body must be a JSON client registration"})
		return
	}
	if len(req.RedirectURIs) == 0 || len(req.RedirectURIs) > maxRedirectURIs {
		writeJSON(w, http.StatusBadRequest, oauthError{"invalid_redirect_uri", "register between 1 and 10 redirect_uris"})
		return
	}
	for _, uri := range req.RedirectURIs {
		if err := checkRedirectURI(uri); err != nil {
			writeJSON(w, http.StatusBadRequest, oauthError{"invalid_redirect_uri", err.Error()})
			return
		}
	}
	if len(req.GrantTypes) > 0 && !slices.Contains(req.GrantTypes, "authorization_code") {
		writeJSON(w, http.StatusBadRequest, oauthError{"invalid_client_metadata", "only the authorization_code grant is supported"})
		return
	}

	client := Client{
		ID:           rand.Text(),
		Name:         clientName(req.ClientName, req.RedirectURIs[0]),
		RedirectURIs: req.RedirectURIs,
		CreatedAt:    s.opts.Now(),
	}
	if err := s.opts.Clients.CreateClient(r.Context(), client); err != nil {
		writeJSON(w, http.StatusInternalServerError, oauthError{"server_error", "could not store the registration"})
		return
	}
	writeJSON(w, http.StatusCreated, registrationResponse{
		ClientID:                client.ID,
		ClientIDIssuedAt:        client.CreatedAt.Unix(),
		ClientName:              client.Name,
		RedirectURIs:            client.RedirectURIs,
		GrantTypes:              []string{"authorization_code"},
		ResponseTypes:           []string{"code"},
		TokenEndpointAuthMethod: "none",
	})
}

// checkRedirectURI accepts https, http on a loopback address (a native app
// listening locally), and an app's own scheme. It refuses schemes a browser
// would run or read locally.
func checkRedirectURI(raw string) error {
	if len(raw) > maxRedirectURILen {
		return errors.New("redirect URI is too long")
	}
	u, err := url.Parse(raw)
	if err != nil || !u.IsAbs() {
		return errors.New("redirect URI must be an absolute URL")
	}
	if u.Fragment != "" || strings.Contains(raw, "#") {
		return errors.New("redirect URI must not have a fragment")
	}
	switch strings.ToLower(u.Scheme) {
	case "https":
		if u.Host == "" {
			return errors.New("https redirect URI needs a host")
		}
	case "http":
		if !isLoopback(u.Hostname()) {
			return errors.New("http redirect URIs are allowed only on a loopback address; use https")
		}
	case "javascript", "data", "file", "vbscript", "blob", "about", "ftp", "ws", "wss":
		return errors.New("redirect URI scheme " + u.Scheme + " is not allowed")
	}
	return nil
}

func isLoopback(host string) bool {
	if strings.EqualFold(host, "localhost") {
		return true
	}
	ip := net.ParseIP(host)
	return ip != nil && ip.IsLoopback()
}

// clientName is the name the consent screen shows: the agent's own, trimmed,
// or else the host it returns to.
func clientName(name, firstRedirect string) string {
	name = strings.Join(strings.Fields(name), " ")
	if utf8.RuneCountInString(name) > maxClientNameLen {
		name = string([]rune(name)[:maxClientNameLen]) + "…"
	}
	if name != "" {
		return name
	}
	if u, err := url.Parse(firstRedirect); err == nil && u.Host != "" {
		return u.Host
	}
	return "An unnamed agent"
}

// allowsRedirect reports whether uri is one the client registered. A loopback
// http redirect matches on any port, since a native app picks a free port each
// time it listens (RFC 8252 §7.3).
func (c *Client) allowsRedirect(uri string) bool {
	if slices.Contains(c.RedirectURIs, uri) {
		return true
	}
	asked, err := url.Parse(uri)
	if err != nil || asked.Scheme != "http" || !isLoopback(asked.Hostname()) {
		return false
	}
	for _, registered := range c.RedirectURIs {
		reg, err := url.Parse(registered)
		if err == nil && reg.Scheme == "http" && reg.Hostname() == asked.Hostname() &&
			reg.Path == asked.Path && reg.RawQuery == asked.RawQuery {
			return true
		}
	}
	return false
}
