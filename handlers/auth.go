package handlers

import (
	"encoding/json"
	"fmt"
	"html/template"
	"log"
	"net/http"
	"net/url"
	"nfl-app-go/middleware"
	"nfl-app-go/models"
	"nfl-app-go/services"
	"os"
	"strings"
	"time"
)

// AuthHandler handles authentication-related HTTP requests
type AuthHandler struct {
	templates    *template.Template
	authService  *services.AuthService
	emailService *services.EmailService
	opts         AuthHandlerOptions
}

// AuthHandlerOptions is how the site is run, as the sign-in pages need it.
type AuthHandlerOptions struct {
	// BehindProxy trusts X-Forwarded-Proto, so an emailed link says https
	// behind the tunnel.
	BehindProxy bool
	// LogResetLinks writes password reset links to the server log, so a local
	// reset works without email. Never set on the live site: anyone who can
	// read the log could then set a member's password.
	LogResetLinks bool
}

// NewAuthHandler creates a new authentication handler
func NewAuthHandler(templates *template.Template, authService *services.AuthService, emailService *services.EmailService, opts AuthHandlerOptions) *AuthHandler {
	return &AuthHandler{
		templates:    templates,
		authService:  authService,
		emailService: emailService,
		opts:         opts,
	}
}

// LoginPage displays the login form
func (h *AuthHandler) LoginPage(w http.ResponseWriter, r *http.Request) {
	// If already authenticated, redirect to home
	if middleware.IsAuthenticated(r) {
		http.Redirect(w, r, "/", http.StatusSeeOther)
		return
	}

	data := struct {
		Title   string
		Error   string
		Success string
		Next    string // where to go after signing in, such as an agent's consent screen
	}{
		Title:   "Login - NFL Games",
		Error:   r.URL.Query().Get("error"),
		Success: r.URL.Query().Get("success"),
		Next:    localPath(r.URL.Query().Get("next")),
	}

	err := h.templates.ExecuteTemplate(w, "login.html", data)
	if err != nil {
		log.Printf("AuthHandler: Template error: %v", err)
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
}

// Login handles the login form submission
func (h *AuthHandler) Login(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
		return
	}

	// Parse form data
	email := r.FormValue("email")
	password := r.FormValue("password")
	next := localPath(r.FormValue("next"))
	loginAgain := func(problem string) {
		q := url.Values{"error": {problem}}
		if next != "" {
			q.Set("next", next)
		}
		http.Redirect(w, r, "/login?"+q.Encode(), http.StatusSeeOther)
	}

	if email == "" || password == "" {
		loginAgain("Please provide both email and password")
		return
	}

	// Authenticate user
	authResponse, err := h.authService.Login(email, password)
	if err != nil {
		log.Printf("AuthHandler: Login failed for %s: %v", email, err)
		loginAgain("Invalid email or password")
		return
	}

	// Set auth cookie
	h.setAuthCookie(w, authResponse.Token)

	log.Printf("AuthHandler: User %s (%s) logged in successfully", authResponse.User.Name, authResponse.User.Email)
	if next == "" {
		next = "/"
	}
	http.Redirect(w, r, next, http.StatusSeeOther)
}

// localPath returns next when it is a path on this site, and "" otherwise, so
// the login page's return address can never send a member to another site.
func localPath(next string) string {
	// "//host" parses as a host and is refused below; "/\host" doesn't, but
	// browsers read it as "//host".
	if !strings.HasPrefix(next, "/") || strings.HasPrefix(next, "/\\") {
		return ""
	}
	u, err := url.Parse(next)
	if err != nil || u.Scheme != "" || u.Host != "" {
		return ""
	}
	return next
}

// LoginAPI handles JSON login requests
func (h *AuthHandler) LoginAPI(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
		return
	}

	var loginReq models.LoginRequest
	if err := json.NewDecoder(r.Body).Decode(&loginReq); err != nil {
		http.Error(w, "Invalid JSON", http.StatusBadRequest)
		return
	}

	if loginReq.Email == "" || loginReq.Password == "" {
		http.Error(w, "Email and password are required", http.StatusBadRequest)
		return
	}

	// Authenticate user
	authResponse, err := h.authService.Login(loginReq.Email, loginReq.Password)
	if err != nil {
		log.Printf("AuthHandler: API login failed for %s: %v", loginReq.Email, err)
		http.Error(w, "Invalid email or password", http.StatusUnauthorized)
		return
	}

	log.Printf("AuthHandler: User %s (%s) logged in via API", authResponse.User.Name, authResponse.User.Email)

	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(authResponse)
}

// Logout handles user logout
func (h *AuthHandler) Logout(w http.ResponseWriter, r *http.Request) {
	// Check if we're behind a proxy (Cloudflare Tunnel)
	behindProxy := os.Getenv("BEHIND_PROXY") == "true"
	secure := !behindProxy // Secure = false if behind proxy, true if direct HTTPS

	// Clear auth cookie
	http.SetCookie(w, &http.Cookie{
		Name:     "auth_token",
		Value:    "",
		Path:     "/",
		Expires:  time.Unix(0, 0),
		HttpOnly: true,
		Secure:   secure, // Adapt based on proxy configuration
		SameSite: http.SameSiteStrictMode,
	})

	log.Printf("AuthHandler: User logged out from %s", r.RemoteAddr)
	http.Redirect(w, r, "/login", http.StatusSeeOther)
}

// What the forgot-password form answers, as the page's status parameter.
const (
	resetRequested    = "requested"
	resetEmailMissing = "email-missing"
)

// ForgotPasswordPage displays the forgot password form. Its messages are a
// fixed set the address picks from: it never shows text from the address.
func (h *AuthHandler) ForgotPasswordPage(w http.ResponseWriter, r *http.Request) {
	data := struct {
		Title   string
		Error   string
		Success string
	}{
		Title: "Forgot Password - NFL Games",
	}
	switch r.URL.Query().Get("status") {
	case resetRequested:
		data.Success = "If that address belongs to a club member, a reset link is on its way. If nothing arrives, contact the club's admin."
	case resetEmailMissing:
		data.Error = "Please enter your email address."
	}

	err := h.templates.ExecuteTemplate(w, "forgot-password.html", data)
	if err != nil {
		log.Printf("AuthHandler: Template error: %v", err)
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
}

// ForgotPassword handles the forgot password form submission. Its answer is the
// same whatever happens to the link, so it never tells who is a club member.
func (h *AuthHandler) ForgotPassword(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
		return
	}

	status := resetEmailMissing
	if email := r.FormValue("email"); email != "" {
		h.emailResetLink(r, email)
		status = resetRequested
	}
	http.Redirect(w, r, "/forgot-password?status="+status, http.StatusSeeOther)
}

// emailResetLink sends a club member a new password reset link. The link goes
// to their inbox and, in development, to the log. A failure is only logged.
func (h *AuthHandler) emailResetLink(r *http.Request, email string) {
	user, err := h.authService.RequestPasswordReset(email)
	if err != nil {
		log.Printf("AuthHandler: Password reset request failed for %s: %v", email, err)
		return
	}

	link := middleware.SiteOrigin(r, h.opts.BehindProxy) + "/reset-password?token=" + user.ResetToken
	if h.opts.LogResetLinks {
		log.Printf("AuthHandler: Password reset link for %s (logged in development only): %s", user.Email, link)
	}
	if err := h.emailService.SendPasswordResetEmail(user.Email, user.Name, link); err != nil {
		log.Printf("AuthHandler: Password reset email to %s was not sent: %v", user.Email, err)
		return
	}
	log.Printf("AuthHandler: Password reset email sent to %s", user.Email)
}

// ResetPasswordPage displays the reset password form
func (h *AuthHandler) ResetPasswordPage(w http.ResponseWriter, r *http.Request) {
	token := r.URL.Query().Get("token")
	if token == "" {
		http.Redirect(w, r, "/login?error=Invalid reset link", http.StatusSeeOther)
		return
	}

	data := struct {
		Title string
		Token string
		Error string
	}{
		Title: "Reset Password - NFL Games",
		Token: token,
		Error: r.URL.Query().Get("error"),
	}

	err := h.templates.ExecuteTemplate(w, "reset-password.html", data)
	if err != nil {
		log.Printf("AuthHandler: Template error: %v", err)
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
}

// ResetPassword handles the reset password form submission
func (h *AuthHandler) ResetPassword(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
		return
	}

	token := r.FormValue("token")
	newPassword := r.FormValue("newPassword")
	confirmPassword := r.FormValue("confirmPassword")

	if token == "" {
		http.Redirect(w, r, "/login?error=Invalid reset link", http.StatusSeeOther)
		return
	}

	if newPassword == "" || confirmPassword == "" {
		http.Redirect(w, r, fmt.Sprintf("/reset-password?token=%s&error=Please fill in all fields", token), http.StatusSeeOther)
		return
	}

	if newPassword != confirmPassword {
		http.Redirect(w, r, fmt.Sprintf("/reset-password?token=%s&error=Passwords do not match", token), http.StatusSeeOther)
		return
	}

	// Reset password
	err := h.authService.ResetPassword(token, newPassword)
	if err != nil {
		log.Printf("AuthHandler: Password reset failed: %v", err)
		http.Redirect(w, r, fmt.Sprintf("/reset-password?token=%s&error=%s", token, err.Error()), http.StatusSeeOther)
		return
	}

	log.Printf("AuthHandler: Password successfully reset")
	http.Redirect(w, r, "/login?success=Password reset successful! Please log in with your new password", http.StatusSeeOther)
}

// Me returns the current user's information
func (h *AuthHandler) Me(w http.ResponseWriter, r *http.Request) {
	user := middleware.GetUserFromContext(r)
	if user == nil {
		http.Error(w, "Unauthorized", http.StatusUnauthorized)
		return
	}

	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(user.ToSafeUser())
}

// setAuthCookie sets the authentication cookie
func (h *AuthHandler) setAuthCookie(w http.ResponseWriter, token string) {
	// Check if we're behind a proxy (Cloudflare Tunnel)
	behindProxy := os.Getenv("BEHIND_PROXY") == "true"
	secure := !behindProxy // Secure = false if behind proxy, true if direct HTTPS

	http.SetCookie(w, &http.Cookie{
		Name:     "auth_token",
		Value:    token,
		Path:     "/",
		Expires:  time.Now().Add(24 * 180 * time.Hour), // 6 months (180 days)
		HttpOnly: true,
		Secure:   secure, // Adapt based on proxy configuration
		SameSite: http.SameSiteStrictMode,
	})
}
