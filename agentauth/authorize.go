package agentauth

import (
	"log"
	"maps"
	"net/http"
	"net/url"
	"slices"

	"nfl-app-go/middleware"
)

// sameSiteParam marks an /authorize request the site sent itself (see
// sendToSignIn). It is not an OAuth parameter.
const sameSiteParam = "same_site"

// authRequest is a validated authorization request.
type authRequest struct {
	client        *Client
	redirectURI   string
	state         string
	codeChallenge string
	resource      string
}

// params are the request's OAuth parameters, to carry it through sign-in and
// the consent form.
func (a *authRequest) params() url.Values {
	return url.Values{
		"response_type":         {"code"},
		"client_id":             {a.client.ID},
		"redirect_uri":          {a.redirectURI},
		"state":                 {a.state},
		"code_challenge":        {a.codeChallenge},
		"code_challenge_method": {"S256"},
		"resource":              {a.resource},
		"scope":                 {Scope},
	}
}

// readAuthRequest validates an authorization request. A request it can't trust
// to redirect (an unknown client or an unregistered redirect URI) gets an error
// page here; any other fault goes back to the client's redirect URI as an
// OAuth error. Either way it has answered and returns nil.
func (s *Server) readAuthRequest(w http.ResponseWriter, r *http.Request, p url.Values) *authRequest {
	client, err := s.opts.Clients.FindClient(r.Context(), p.Get("client_id"))
	if err != nil {
		log.Printf("agentauth: find client: %v", err)
		http.Error(w, "Something went wrong. Try connecting the agent again.", http.StatusInternalServerError)
		return nil
	}
	if client == nil {
		http.Error(w, "This agent isn't registered with the NFL Parlay Club. Try connecting it again from the agent.", http.StatusBadRequest)
		return nil
	}
	redirectURI := p.Get("redirect_uri")
	if redirectURI == "" && len(client.RedirectURIs) == 1 {
		redirectURI = client.RedirectURIs[0]
	}
	if redirectURI == "" || !client.allowsRedirect(redirectURI) {
		http.Error(w, "This agent asked to return to an address it didn't register, so the club won't send you there.", http.StatusBadRequest)
		return nil
	}

	req := &authRequest{
		client:        client,
		redirectURI:   redirectURI,
		state:         p.Get("state"),
		codeChallenge: p.Get("code_challenge"),
		resource:      p.Get("resource"),
	}
	fault := func(code, description string) *authRequest {
		s.redirectBack(w, r, req, url.Values{"error": {code}, "error_description": {description}})
		return nil
	}
	switch {
	case p.Get("response_type") != "code":
		return fault("unsupported_response_type", "only response_type=code is supported")
	case p.Get("code_challenge_method") != "S256" || !validPKCEValue(req.codeChallenge):
		return fault("invalid_request", "PKCE is required: send an S256 code_challenge with code_challenge_method=S256")
	case req.resource == "":
		req.resource = s.resource(r)
	case req.resource != s.resource(r):
		return fault("invalid_target", "this server only issues tokens for "+s.resource(r))
	}
	return req
}

// authorizePage starts an agent's sign-in: the consent screen for a signed-in
// club member, the login page for anyone else.
func (s *Server) authorizePage(w http.ResponseWriter, r *http.Request) {
	req := s.readAuthRequest(w, r, r.URL.Query())
	if req == nil {
		return
	}
	member := middleware.GetUserFromContext(r)
	if member == nil {
		s.sendToSignIn(w, r, req)
		return
	}
	s.render(w, "agent-consent", consentPage{
		Title:      "Connect " + req.client.Name + " - NFL Parlay Club",
		ClientName: req.client.Name,
		ReturnHost: returnHost(req.redirectURI),
		MemberName: member.Name,
		Fields:     hiddenFields(req.params()),
	})
}

// sendToSignIn sends a club member with no visible session to the login page.
//
// The site's session cookie is SameSite=Strict, so a browser arriving from the
// agent host withholds it even when the member is signed in. The first time,
// the site answers with a page that refreshes to the same request: that
// navigation starts on the site, so the cookie comes along. Only a request the
// site sent itself, and that still has no session, goes on to the login page,
// which returns here once the member signs in.
func (s *Server) sendToSignIn(w http.ResponseWriter, r *http.Request, req *authRequest) {
	retry := req.params()
	if r.URL.Query().Get(sameSiteParam) == "" {
		retry.Set(sameSiteParam, "1")
		sameSite := "/authorize?" + retry.Encode()
		w.Header().Set("Refresh", "0; url="+sameSite)
		s.render(w, "agent-continue", continuePage{Title: "NFL Parlay Club", URL: sameSite})
		return
	}
	afterLogin := "/authorize?" + retry.Encode()
	http.Redirect(w, r, "/login?next="+url.QueryEscape(afterLogin), http.StatusSeeOther)
}

// consent takes the club member's answer on the consent screen.
func (s *Server) consent(w http.ResponseWriter, r *http.Request) {
	r.Body = http.MaxBytesReader(w, r.Body, 64<<10)
	if err := r.ParseForm(); err != nil {
		http.Error(w, "Bad form", http.StatusBadRequest)
		return
	}
	req := s.readAuthRequest(w, r, r.PostForm)
	if req == nil {
		return
	}
	member := middleware.GetUserFromContext(r)
	if member == nil {
		// Signed out since the screen was shown: start again with sign-in.
		http.Redirect(w, r, "/authorize?"+req.params().Encode(), http.StatusSeeOther)
		return
	}
	if r.PostForm.Get("decision") != "approve" {
		s.redirectBack(w, r, req, url.Values{"error": {"access_denied"}, "error_description": {"the club member declined"}})
		return
	}
	code := s.codes.issue(grant{
		clientID:      req.client.ID,
		redirectURI:   req.redirectURI,
		codeChallenge: req.codeChallenge,
		resource:      req.resource,
		memberID:      member.ID,
	}, s.opts.Now())
	log.Printf("agentauth: %s (member %d) approved agent %q", member.Name, member.ID, req.client.Name)
	s.redirectBack(w, r, req, url.Values{"code": {code}})
}

// redirectBack sends the browser to the client's redirect URI with the
// authorization response, plus state and the issuer (RFC 9207).
func (s *Server) redirectBack(w http.ResponseWriter, r *http.Request, req *authRequest, response url.Values) {
	u, err := url.Parse(req.redirectURI)
	if err != nil {
		http.Error(w, "Bad redirect URI", http.StatusBadRequest)
		return
	}
	q := u.Query()
	for k, v := range response {
		q[k] = v
	}
	if req.state != "" {
		q.Set("state", req.state)
	}
	q.Set("iss", s.issuer(r))
	u.RawQuery = q.Encode()
	http.Redirect(w, r, u.String(), http.StatusSeeOther)
}

type consentPage struct {
	Title      string
	ClientName string
	ReturnHost string
	MemberName string
	Fields     []hiddenField
}

type continuePage struct {
	Title string
	URL   string
}

type hiddenField struct{ Name, Value string }

func hiddenFields(v url.Values) []hiddenField {
	var out []hiddenField
	for _, name := range slices.Sorted(maps.Keys(v)) {
		out = append(out, hiddenField{name, v.Get(name)})
	}
	return out
}

// returnHost names where approving sends the member, so a misleading agent
// name can't hide it.
func returnHost(redirectURI string) string {
	u, err := url.Parse(redirectURI)
	if err != nil {
		return redirectURI
	}
	if u.Host != "" {
		return u.Host
	}
	return u.Scheme + ":"
}

func (s *Server) render(w http.ResponseWriter, name string, data any) {
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	if err := s.opts.Templates.ExecuteTemplate(w, name, data); err != nil {
		log.Printf("agentauth: render %s: %v", name, err)
		http.Error(w, "Something went wrong", http.StatusInternalServerError)
	}
}
