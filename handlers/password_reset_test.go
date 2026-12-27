package handlers_test

import (
	"bufio"
	"bytes"
	"errors"
	"fmt"
	"io"
	"log"
	"net"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"regexp"
	"strings"
	"sync"
	"testing"

	"nfl-app-go/handlers"
	"nfl-app-go/logging"
	"nfl-app-go/middleware"
	"nfl-app-go/models"
	"nfl-app-go/services"

	"github.com/gorilla/mux"
)

// These tests sit at Seam 2, the HTTP auth boundary: the real sign-in and
// password reset pages and the real sign-in middleware, over a faked member
// store and a mail server each test chooses.

const (
	resetEmail   = "avery@club.test"
	otherEmail   = "blair@club.test"
	unknownEmail = "nobody@club.test"
	oldPassword  = "old-password"
	newPassword  = "new-password"
)

// fakeMemberStore is the members collection. It hands out copies, as a database
// does, so a change that was never saved is never seen.
type fakeMemberStore struct {
	mu       sync.Mutex
	members  map[int]models.User
	failSave bool
}

func newFakeMemberStore(t *testing.T) *fakeMemberStore {
	t.Helper()
	store := &fakeMemberStore{members: map[int]models.User{}}
	for id, email := range map[int]string{0: resetEmail, 1: otherEmail} { // member 0 is a real club member
		u := models.User{ID: id, Name: "Member", Email: email}
		if err := u.HashPassword(oldPassword); err != nil {
			t.Fatal(err)
		}
		store.members[id] = u
	}
	return store
}

func (s *fakeMemberStore) find(match func(models.User) bool) (*models.User, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, u := range s.members {
		if match(u) {
			return &u, nil
		}
	}
	return nil, errors.New("user not found")
}

func (s *fakeMemberStore) GetUserByEmail(email string) (*models.User, error) {
	return s.find(func(u models.User) bool { return strings.EqualFold(u.Email, email) })
}

func (s *fakeMemberStore) GetUserByID(id int) (*models.User, error) {
	return s.find(func(u models.User) bool { return u.ID == id })
}

func (s *fakeMemberStore) GetUserByResetToken(token string) (*models.User, error) {
	return s.find(func(u models.User) bool { return u.ResetToken == token })
}

func (s *fakeMemberStore) CreateUser(*models.User) error { return errors.New("not supported") }

func (s *fakeMemberStore) UpdateUser(u *models.User) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.failSave {
		return errors.New("the database is down")
	}
	s.members[u.ID] = *u
	return nil
}

// resetToken is the token of the member's outstanding reset link.
func (s *fakeMemberStore) resetToken(t *testing.T) string {
	t.Helper()
	u, err := s.GetUserByEmail(resetEmail)
	if err != nil || u.ResetToken == "" {
		t.Fatalf("no reset link was made for %s (%v)", resetEmail, err)
	}
	return u.ResetToken
}

// mailServer is a mail server on this machine that keeps what it is sent.
type mailServer struct {
	config services.EmailConfig
	refuse bool // answers a finished message with an error that quotes its link, as a spam filter does
	mu     sync.Mutex
	mail   string
}

func newMailServer(t *testing.T, refuse bool) *mailServer {
	t.Helper()
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { listener.Close() })
	m := &mailServer{config: mailAt(listener.Addr()), refuse: refuse}
	go func() {
		for {
			conn, err := listener.Accept()
			if err != nil {
				return
			}
			go m.serve(conn)
		}
	}()
	return m
}

// mailAt is email set up to use the mail server at an address.
func mailAt(addr net.Addr) services.EmailConfig {
	host, port, _ := net.SplitHostPort(addr.String())
	return services.EmailConfig{SMTPHost: host, SMTPPort: port, SMTPUsername: "club", SMTPPassword: "secret", FromEmail: "club@club.test"}
}

// unreachableMail is email set up with a mail server nothing listens on.
func unreachableMail(t *testing.T) services.EmailConfig {
	t.Helper()
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer listener.Close()
	return mailAt(listener.Addr())
}

var linkInMail = regexp.MustCompile(`http\S+token=\w+`)

func (m *mailServer) serve(conn net.Conn) {
	defer conn.Close()
	lines := bufio.NewScanner(conn)
	reply := func(s string) { _, _ = io.WriteString(conn, s+"\r\n") }
	reply("220 ready")
	for lines.Scan() {
		verb, _, _ := strings.Cut(strings.ToUpper(lines.Text()), " ")
		switch verb {
		case "EHLO":
			reply("250-hello\r\n250 AUTH PLAIN")
		case "AUTH":
			reply("235 signed in")
		case "DATA":
			reply("354 go on")
			var mail strings.Builder
			for lines.Scan() && lines.Text() != "." {
				mail.WriteString(lines.Text() + "\n")
			}
			if m.refuse {
				reply("550 blocked link " + linkInMail.FindString(mail.String()))
				continue
			}
			m.mu.Lock()
			m.mail += mail.String()
			m.mu.Unlock()
			reply("250 accepted")
		default:
			reply("250 ok")
		}
	}
}

func (m *mailServer) received() string {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.mail
}

// resetSite is the site's sign-in and reset pages, one page that needs sign-in
// and one public page, which says "visitor" or the member's email.
type resetSite struct {
	router  http.Handler
	members *fakeMemberStore
	log     *safeBuffer
}

// safeBuffer collects the server log.
type safeBuffer struct {
	mu  sync.Mutex
	buf bytes.Buffer
}

func (b *safeBuffer) Write(p []byte) (int, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.buf.Write(p)
}

func (b *safeBuffer) String() string {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.buf.String()
}

func newResetSite(t *testing.T, mail services.EmailConfig, opts handlers.AuthHandlerOptions) *resetSite {
	t.Helper()
	site := &resetSite{members: newFakeMemberStore(t), log: &safeBuffer{}}
	log.SetOutput(site.log)
	logged := logging.DefaultConfig()
	logged.Output = site.log
	logging.Configure(logged)
	t.Cleanup(func() {
		log.SetOutput(os.Stderr)
		logging.Configure(logging.DefaultConfig())
	})

	authService := services.NewAuthService(site.members, "test-jwt-secret")
	auth := handlers.NewAuthHandler(parseTemplates(t), authService, services.NewEmailService(mail), opts)
	signIn := middleware.NewAuthMiddleware(authService)
	r := mux.NewRouter()
	r.HandleFunc("/login", auth.LoginPage).Methods("GET")
	r.HandleFunc("/login", auth.Login).Methods("POST")
	r.HandleFunc("/forgot-password", auth.ForgotPasswordPage).Methods("GET")
	r.HandleFunc("/forgot-password", auth.ForgotPassword).Methods("POST")
	r.HandleFunc("/reset-password", auth.ResetPasswordPage).Methods("GET")
	r.HandleFunc("/reset-password", auth.ResetPassword).Methods("POST")
	r.Handle("/members-only", signIn.RequireAuth(http.HandlerFunc(auth.Me)))
	r.Handle("/public", signIn.OptionalAuth(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		who := "visitor"
		if u := middleware.GetUserFromContext(r); u != nil {
			who = u.Email
		}
		_, _ = io.WriteString(w, who)
	})))
	site.router = r
	return site
}

func (s *resetSite) do(r *http.Request) *httptest.ResponseRecorder {
	w := httptest.NewRecorder()
	s.router.ServeHTTP(w, r)
	return w
}

func (s *resetSite) get(target string) *httptest.ResponseRecorder {
	// Browsers send a space in an address as %20.
	return s.do(httptest.NewRequest(http.MethodGet, strings.ReplaceAll(target, " ", "%20"), nil))
}

func formPost(target string, fields url.Values) *http.Request {
	r := httptest.NewRequest(http.MethodPost, target, strings.NewReader(fields.Encode()))
	r.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	return r
}

// forgot submits the forgot-password form and returns the answer: the response
// and the page it leads to.
func (s *resetSite) forgot(t *testing.T, email string) answer {
	t.Helper()
	w := s.do(formPost("/forgot-password", url.Values{"email": {email}}))
	a := answer{status: w.Code, location: w.Header().Get("Location"), body: w.Body.String()}
	if a.location == "" {
		t.Fatalf("submitting %s: status %d and no redirect", email, a.status)
	}
	page := s.get(a.location)
	if page.Code != http.StatusOK {
		t.Fatalf("the page after submitting %s: status %d", email, page.Code)
	}
	a.page = page.Body.String()
	return a
}

type answer struct {
	status               int
	location, body, page string
}

// reset sets the member's new password through their outstanding link.
func (s *resetSite) reset(t *testing.T) {
	t.Helper()
	s.forgot(t, resetEmail)
	w := s.submitReset(s.members.resetToken(t))
	if location := w.Header().Get("Location"); !strings.HasPrefix(location, "/login?success=") {
		t.Fatalf("resetting the password: status %d, sent to %q", w.Code, location)
	}
}

func (s *resetSite) submitReset(token string) *httptest.ResponseRecorder {
	return s.do(formPost("/reset-password", url.Values{"token": {token}, "newPassword": {newPassword}, "confirmPassword": {newPassword}}))
}

// signIn returns the browser's session cookie, or nil when sign-in is refused.
func (s *resetSite) signIn(email, password string) *http.Cookie {
	for _, c := range s.do(formPost("/login", url.Values{"email": {email}, "password": {password}})).Result().Cookies() {
		if c.Name == "auth_token" {
			return c
		}
	}
	return nil
}

// whoIs asks both kinds of page who the browser is.
func (s *resetSite) whoIs(t *testing.T, cookie *http.Cookie) (membersOnlyStatus int, publicSees string) {
	t.Helper()
	if cookie == nil {
		t.Fatal("the browser has no session: sign-in was refused")
	}
	r := httptest.NewRequest(http.MethodGet, "/members-only", nil)
	r.AddCookie(cookie)
	membersOnlyStatus = s.do(r).Code
	r = httptest.NewRequest(http.MethodGet, "/public", nil)
	r.AddCookie(cookie)
	return membersOnlyStatus, s.do(r).Body.String()
}

const oneAnswer = "If that address belongs to a club member, a reset link is on its way. If nothing arrives, contact the club&#39;s admin."

func TestForgotPasswordGivesOneAnswerAndNeverTheLink(t *testing.T) {
	working := newMailServer(t, false)
	for name, tt := range map[string]struct {
		mail     services.EmailConfig
		email    string
		failSave bool
	}{
		"email sent":              {mail: working.config, email: resetEmail},
		"unknown email":           {mail: working.config, email: unknownEmail},
		"mail server unreachable": {mail: unreachableMail(t), email: resetEmail},
		"mail server refuses it":  {mail: newMailServer(t, true).config, email: resetEmail},
		"email not set up":        {email: resetEmail},
		"unknown, email not set":  {email: unknownEmail},
		"database down":           {mail: working.config, email: resetEmail, failSave: true},
	} {
		for _, logLinks := range []bool{false, true} {
			t.Run(fmt.Sprintf("%s, links logged %v", name, logLinks), func(t *testing.T) {
				site := newResetSite(t, tt.mail, handlers.AuthHandlerOptions{LogResetLinks: logLinks})
				site.members.failSave = tt.failSave
				got := site.forgot(t, tt.email)

				if got.status != http.StatusSeeOther || got.location != "/forgot-password?status=requested" {
					t.Errorf("answered %d to %q; want 303 to /forgot-password?status=requested", got.status, got.location)
				}
				if !strings.Contains(got.page, oneAnswer) {
					t.Errorf("the page doesn't give the one answer:\n%s", messages(got.page))
				}
				if tt.email != resetEmail || tt.failSave {
					return
				}
				token := site.members.resetToken(t)
				for where, text := range map[string]string{"response": got.body, "redirect": got.location, "page": got.page} {
					if strings.Contains(text, token) || strings.Contains(text, "/reset-password") {
						t.Errorf("the %s gives away the reset link:\n%s", where, text)
					}
				}
			})
		}
	}
}

var messageBox = regexp.MustCompile(`(?s)<div class="(?:error|success)-message">.*?</div>`)

// messages are the message boxes on a page, for a readable failure.
func messages(page string) string { return strings.Join(messageBox.FindAllString(page, -1), "\n") }

func TestForgotPasswordAsksForAMissingEmail(t *testing.T) {
	site := newResetSite(t, services.EmailConfig{}, handlers.AuthHandlerOptions{})
	if got := site.forgot(t, ""); !strings.Contains(got.page, "Please enter your email address.") {
		t.Errorf("an empty form should ask for the email address, got:\n%s", messages(got.page))
	}
}

func TestForgotPasswordPageNeverShowsTextFromItsAddress(t *testing.T) {
	site := newResetSite(t, services.EmailConfig{}, handlers.AuthHandlerOptions{LogResetLinks: true})
	const marker = "planted"
	for _, status := range []string{"", "requested", "email-missing", "generated"} {
		for _, param := range []string{"status", "success", "error", "resetUrl", "email", "token"} {
			q := url.Values{"status": {status}, "success": {"generated"}}
			q.Set(param, `'><script>`+marker+`()</script>`)
			page := site.get("/forgot-password?" + q.Encode()).Body.String()
			if strings.Contains(page, marker) {
				t.Errorf("with status %q, text from the %q parameter is on the page:\n%s", status, param, messages(page))
			}
		}
	}
}

// partOfToken finds the start of a token as well as the whole of it.
func partOfToken(log, token string) bool { return strings.Contains(log, token[:6]) }

func TestInProductionNoLogLineCarriesAResetLink(t *testing.T) {
	for name, tt := range map[string]struct {
		mail     services.EmailConfig
		wantFail bool
	}{
		"email sent":              {mail: newMailServer(t, false).config},
		"mail server unreachable": {mail: unreachableMail(t), wantFail: true},
		"mail server refuses it":  {mail: newMailServer(t, true).config, wantFail: true},
		"email not set up":        {wantFail: true},
	} {
		t.Run(name, func(t *testing.T) {
			site := newResetSite(t, tt.mail, handlers.AuthHandlerOptions{})
			site.forgot(t, resetEmail)
			token := site.members.resetToken(t)
			if failed := strings.Contains(site.log.String(), "Password reset email to "+resetEmail+" was not sent"); failed != tt.wantFail {
				t.Errorf("the log reports a failed send: %v; want %v\n%s", failed, tt.wantFail, site.log)
			}
			if w := site.submitReset(token); !strings.HasPrefix(w.Header().Get("Location"), "/login?success=") {
				t.Fatalf("the reset was refused: %q", w.Header().Get("Location"))
			}
			if got := site.log.String(); partOfToken(got, token) || strings.Contains(got, "/reset-password") {
				t.Errorf("the log gives away the reset link:\n%s", got)
			}
		})
	}
}

func TestInDevelopmentTheResetLinkIsLogged(t *testing.T) {
	for name, mail := range map[string]services.EmailConfig{"email not set up": {}, "mail server unreachable": unreachableMail(t)} {
		t.Run(name, func(t *testing.T) {
			site := newResetSite(t, mail, handlers.AuthHandlerOptions{LogResetLinks: true})
			site.forgot(t, resetEmail)
			if want := "http://example.com/reset-password?token=" + site.members.resetToken(t); !strings.Contains(site.log.String(), want) {
				t.Errorf("the log should carry %s, got:\n%s", want, site.log)
			}
		})
	}
}

func TestTheEmailedLinkUsesTheSchemeTheMemberCameBy(t *testing.T) {
	for name, tt := range map[string]struct {
		behindProxy bool
		forwarded   string
		want        string
	}{
		"through the proxy over https":           {true, "https", "https://"},
		"through the proxy over http":            {true, "http", "http://"},
		"a plain local run":                      {false, "", "http://"},
		"a local run ignores a forwarded scheme": {false, "https", "http://"},
	} {
		t.Run(name, func(t *testing.T) {
			mail := newMailServer(t, false)
			site := newResetSite(t, mail.config, handlers.AuthHandlerOptions{BehindProxy: tt.behindProxy})
			r := formPost("/forgot-password", url.Values{"email": {resetEmail}})
			r.Host = "club.test"
			if tt.forwarded != "" {
				r.Header.Set("X-Forwarded-Proto", tt.forwarded)
			}
			site.do(r)
			if want := tt.want + "club.test/reset-password?token=" + site.members.resetToken(t); !strings.Contains(mail.received(), want) {
				t.Errorf("the email should link to %s, got:\n%s", want, mail.received())
			}
		})
	}
}

func TestAResetSignsOutTheMembersOtherBrowsers(t *testing.T) {
	site := newResetSite(t, services.EmailConfig{}, handlers.AuthHandlerOptions{})
	before, other := site.signIn(resetEmail, oldPassword), site.signIn(otherEmail, oldPassword)
	if code, who := site.whoIs(t, before); code != http.StatusOK || who != resetEmail {
		t.Fatalf("before the reset: members-only page %d, public page sees %q", code, who)
	}

	site.reset(t)

	if code, who := site.whoIs(t, before); code != http.StatusUnauthorized || who != "visitor" {
		t.Errorf("the browser signed in before the reset: members-only page %d, public page sees %q; want 401 and a visitor", code, who)
	}
	if code, who := site.whoIs(t, other); code != http.StatusOK || who != otherEmail {
		t.Errorf("another member's browser: members-only page %d, public page sees %q; want still signed in", code, who)
	}
	if site.signIn(resetEmail, oldPassword) != nil {
		t.Error("the old password still signs in")
	}
	// Straight away, so within the same second as the reset and the old session.
	after := site.signIn(resetEmail, newPassword)
	if code, who := site.whoIs(t, after); code != http.StatusOK || who != resetEmail {
		t.Errorf("signing in with the new password: members-only page %d, public page sees %q; want signed in", code, who)
	}

	site.reset(t)
	if code, _ := site.whoIs(t, after); code != http.StatusUnauthorized {
		t.Errorf("a second reset left the browser signed in after the first one signed in: %d", code)
	}
}

func TestAskingForALinkSignsNobodyOut(t *testing.T) {
	site := newResetSite(t, services.EmailConfig{}, handlers.AuthHandlerOptions{})
	browser := site.signIn(resetEmail, oldPassword)
	site.forgot(t, resetEmail)
	if code, _ := site.whoIs(t, browser); code != http.StatusOK {
		t.Errorf("anyone can ask for a link, so asking should sign nobody out: status %d", code)
	}
}

// sessionFromBeforeTheDeploy is a session cookie as the site made them before a
// reset ended old sessions: member 0, signed with the test secret, until 2100.
const sessionFromBeforeTheDeploy = "eyJhbGciOiJIUzI1NiIsInR5cCI6IkpXVCJ9.eyJ1c2VyX2lkIjowLCJlbWFpbCI6ImF2ZXJ5QGNsdWIudGVzdCIsIm5hbWUiOiJNZW1iZXIiLCJpc3MiOiJuZmwtYXBwLWdvIiwiZXhwIjo0MTAyNDQ0ODAwLCJuYmYiOjE3ODI4NjQwMDAsImlhdCI6MTc4Mjg2NDAwMH0." +
	"k3GylF0dvFhh42IrXfJHG_boCIlxbNmvjTNVMb9kdo4"

func TestAMemberWhoNeverResetStaysSignedInThroughTheDeploy(t *testing.T) {
	site := newResetSite(t, services.EmailConfig{}, handlers.AuthHandlerOptions{})
	browser := &http.Cookie{Name: "auth_token", Value: sessionFromBeforeTheDeploy}
	if code, who := site.whoIs(t, browser); code != http.StatusOK || who != resetEmail {
		t.Errorf("members-only page %d, public page sees %q; want still signed in", code, who)
	}
	site.reset(t)
	if code, who := site.whoIs(t, browser); code != http.StatusUnauthorized || who != "visitor" {
		t.Errorf("after a reset: members-only page %d, public page sees %q; want 401 and a visitor", code, who)
	}
}

// The pick form posts through HTMX, which shows nothing for a 401. Without this
// a member whose session a reset ended would press Submit and see no reaction.
func TestASignedOutHTMXRequestGoesToTheLoginPage(t *testing.T) {
	site := newResetSite(t, services.EmailConfig{}, handlers.AuthHandlerOptions{})
	r := httptest.NewRequest(http.MethodGet, "/members-only", nil)
	if got := site.do(r).Header().Get("HX-Redirect"); got != "" {
		t.Errorf("a request HTMX didn't make got HX-Redirect %q", got)
	}
	r.Header.Set("HX-Request", "true")
	if w := site.do(r); w.Code != http.StatusUnauthorized || w.Header().Get("HX-Redirect") != "/login" {
		t.Errorf("status %d, HX-Redirect %q; want 401 and /login", w.Code, w.Header().Get("HX-Redirect"))
	}
}
