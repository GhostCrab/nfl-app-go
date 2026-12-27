package services

import (
	"bytes"
	"crypto/tls"
	"errors"
	"fmt"
	"html/template"
	"log"
	"net"
	"net/smtp"
	"net/textproto"
	texttemplate "text/template"
	"time"
)

// EmailConfig holds SMTP configuration
type EmailConfig struct {
	SMTPHost     string
	SMTPPort     string
	SMTPUsername string
	SMTPPassword string
	FromEmail    string
	FromName     string
}

// EmailService handles sending emails
type EmailService struct {
	config  EmailConfig
	timeout time.Duration // for one whole conversation with the mail server
}

var errEmailNotConfigured = errors.New("email service not configured")

// NewEmailService creates a new email service
func NewEmailService(config EmailConfig) *EmailService {
	return &EmailService{
		config:  config,
		timeout: 20 * time.Second,
	}
}

// SendPasswordResetEmail sends a password reset email
func (e *EmailService) SendPasswordResetEmail(toEmail, toName, resetURL string) error {
	if !e.IsConfigured() {
		return errEmailNotConfigured
	}
	subject, textBody, htmlBody, err := renderPasswordReset(toName, toEmail, resetURL)
	if err != nil {
		return err
	}
	return e.sendEmail(toEmail, subject, textBody, htmlBody)
}

// ResetLinkNotice is what the startup log says about password reset links when
// email isn't working.
func ResetLinkNotice(linksLogged bool) string {
	if linksLogged {
		return "Password reset links are written to this log, in development only"
	}
	return "Password reset links can't reach members until email works"
}

// renderPasswordReset builds the subject, plain text and HTML of a password reset email.
func renderPasswordReset(toName, toEmail, resetURL string) (subject, textBody, htmlBody string, err error) {
	subject = "Reset your NFL Parlay Club password"

	// HTML email template
	htmlTemplate := `
<!DOCTYPE html>
<html>
<head>
    <meta charset="UTF-8">
    <meta name="viewport" content="width=device-width, initial-scale=1.0">
    <title>Password Reset</title>
    <style>
        body { font-family: Arial, sans-serif; line-height: 1.6; margin: 0; padding: 20px; background-color: #f4f4f4; }
        .container { max-width: 600px; margin: 0 auto; background: white; padding: 20px; border-radius: 8px; box-shadow: 0 2px 10px rgba(0,0,0,0.1); }
        .header { text-align: center; margin-bottom: 30px; }
        .header h1 { color: #2c3e50; margin: 0; }
        .content { margin-bottom: 30px; }
        .button { display: inline-block; padding: 12px 24px; background-color: #3b82f6; color: white; text-decoration: none; border-radius: 4px; font-weight: bold; }
        .button:hover { background-color: #2563eb; }
        .footer { text-align: center; font-size: 0.9em; color: #666; margin-top: 30px; padding-top: 20px; border-top: 1px solid #eee; }
        .warning { background-color: #fff3cd; border: 1px solid #ffeaa7; padding: 15px; border-radius: 4px; margin: 20px 0; }
    </style>
</head>
<body>
    <div class="container">
        <div class="header">
            <h1>NFL Parlay Club</h1>
            <h2>Reset your password</h2>
        </div>

        <div class="content">
            <p>Hi {{.Name}},</p>

            <p>Someone asked to reset the password for your NFL Parlay Club account. If that was you, use the button below to choose a new one.</p>

            <p style="text-align: center; margin: 30px 0;">
                <a href="{{.ResetURL}}" class="button">Reset password</a>
            </p>

            <div class="warning">
                <ul>
                    <li>The link works for 24 hours.</li>
                    <li>If you didn't ask for this, ignore this email and your password stays as it is.</li>
                    <li>Don't forward the link. Anyone who has it can set your password.</li>
                </ul>
            </div>

            <p>If the button doesn't work, paste this link into your browser:</p>
            <p style="word-break: break-all; background-color: #f8f9fa; padding: 10px; border-radius: 4px; font-family: monospace;">
                {{.ResetURL}}
            </p>
        </div>
        
        <div class="footer">
            <p>Sent to {{.Email}} because a password reset was requested for your account. Questions? Ask the club admin.</p>
        </div>
    </div>
</body>
</html>`

	// Plain text version
	textTemplate := `
Hi {{.Name}},

Someone asked to reset the password for your NFL Parlay Club account. If that was you, use this link to choose a new one:
{{.ResetURL}}

- The link works for 24 hours.
- If you didn't ask for this, ignore this email and your password stays as it is.
- Don't forward the link. Anyone who has it can set your password.

Sent to {{.Email}} because a password reset was requested for your account. Questions? Ask the club admin.

NFL Parlay Club
`

	// Template data
	data := struct {
		Name     string
		Email    string
		ResetURL string
	}{
		Name:     toName,
		Email:    toEmail,
		ResetURL: resetURL,
	}

	// Parse templates
	htmlTmpl, err := template.New("html").Parse(htmlTemplate)
	if err != nil {
		return "", "", "", fmt.Errorf("failed to parse HTML template: %v", err)
	}

	textTmpl, err := texttemplate.New("text").Parse(textTemplate)
	if err != nil {
		return "", "", "", fmt.Errorf("failed to parse text template: %v", err)
	}

	// Execute templates
	var htmlBuf bytes.Buffer
	if err := htmlTmpl.Execute(&htmlBuf, data); err != nil {
		return "", "", "", fmt.Errorf("failed to execute HTML template: %v", err)
	}

	var textBuf bytes.Buffer
	if err := textTmpl.Execute(&textBuf, data); err != nil {
		return "", "", "", fmt.Errorf("failed to execute text template: %v", err)
	}

	return subject, textBuf.String(), htmlBuf.String(), nil
}

// connect signs in to the mail server, over TLS where it is offered. The
// connection fails after the timeout, so a silent mail server can't hold up the
// page that is waiting on it.
func (e *EmailService) connect() (*smtp.Client, error) {
	smtpAddr := fmt.Sprintf("%s:%s", e.config.SMTPHost, e.config.SMTPPort)
	conn, err := net.DialTimeout("tcp", smtpAddr, e.timeout)
	if err != nil {
		return nil, fmt.Errorf("failed to connect to SMTP server: %v", err)
	}
	if err := conn.SetDeadline(time.Now().Add(e.timeout)); err != nil {
		conn.Close()
		return nil, fmt.Errorf("failed to set a deadline on the SMTP connection: %v", err)
	}

	client, err := smtp.NewClient(conn, e.config.SMTPHost)
	if err != nil {
		conn.Close()
		return nil, fmt.Errorf("failed to create SMTP client: %v", err)
	}

	if ok, _ := client.Extension("STARTTLS"); ok {
		tlsConfig := &tls.Config{
			ServerName:         e.config.SMTPHost,
			InsecureSkipVerify: false,
		}
		if err = client.StartTLS(tlsConfig); err != nil {
			client.Close()
			return nil, fmt.Errorf("failed to start TLS: %v", err)
		}
	}

	auth := smtp.PlainAuth("", e.config.SMTPUsername, e.config.SMTPPassword, e.config.SMTPHost)
	if err = client.Auth(auth); err != nil {
		client.Close()
		return nil, fmt.Errorf("SMTP authentication failed: %v", err)
	}
	return client, nil
}

// sendEmail sends an email using SMTP with TLS support
func (e *EmailService) sendEmail(to, subject, textBody, htmlBody string) error {
	client, err := e.connect()
	if err != nil {
		return err
	}
	defer client.Close()

	// Set sender
	if err = client.Mail(e.config.FromEmail); err != nil {
		return fmt.Errorf("failed to set sender: %v", err)
	}

	// Set recipient
	if err = client.Rcpt(to); err != nil {
		return fmt.Errorf("failed to set recipient: %v", err)
	}

	// Send email body
	writer, err := client.Data()
	if err != nil {
		return fmt.Errorf("failed to get data writer: %v", err)
	}

	// Email headers and body
	from := fmt.Sprintf("%s <%s>", e.config.FromName, e.config.FromEmail)

	// Create multipart message
	boundary := "boundary123456789"

	msg := fmt.Sprintf(`From: %s
To: %s
Subject: %s
MIME-Version: 1.0
Content-Type: multipart/alternative; boundary="%s"

--%s
Content-Type: text/plain; charset=UTF-8

%s

--%s
Content-Type: text/html; charset=UTF-8

%s

--%s--
`, from, to, subject, boundary, boundary, textBody, boundary, htmlBody, boundary)

	_, err = writer.Write([]byte(msg))
	if err != nil {
		return fmt.Errorf("failed to write email body: %v", err)
	}
	// The mail server accepts or refuses the message here. Its words may quote
	// the message, such as a reset link it blocked, so only its code is kept.
	if err = writer.Close(); err != nil {
		var refusal *textproto.Error
		if errors.As(err, &refusal) {
			return fmt.Errorf("mail server refused the email with code %d", refusal.Code)
		}
		return fmt.Errorf("failed to finish the email: %v", err)
	}

	log.Printf("Email sent to %s: %s", to, subject)
	return nil
}

// IsConfigured checks if the email service is properly configured
func (e *EmailService) IsConfigured() bool {
	return e.config.SMTPHost != "" &&
		e.config.SMTPPort != "" &&
		e.config.SMTPUsername != "" &&
		e.config.SMTPPassword != "" &&
		e.config.FromEmail != ""
}

// TestConnection tests the SMTP connection
func (e *EmailService) TestConnection() error {
	if !e.IsConfigured() {
		return errEmailNotConfigured
	}
	client, err := e.connect()
	if err != nil {
		return err
	}
	defer client.Close()
	return nil
}
