package services

import (
	"net"
	"strings"
	"testing"
	"time"
)

// A mail server that takes the connection and never speaks would otherwise hold
// the forgot-password page until the proxy gives up on it.
func TestASilentMailServerIsAFailedSend(t *testing.T) {
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer listener.Close()
	host, port, _ := net.SplitHostPort(listener.Addr().String())
	email := NewEmailService(EmailConfig{SMTPHost: host, SMTPPort: port, SMTPUsername: "club", SMTPPassword: "secret", FromEmail: "club@club.test"})
	if email.timeout <= 0 || email.timeout > time.Minute {
		t.Errorf("a send may take up to %v; want well under the proxy's 100 s", email.timeout)
	}
	email.timeout = 50 * time.Millisecond

	sent := make(chan error, 1)
	go func() {
		sent <- email.SendPasswordResetEmail("avery@club.test", "Avery", "https://club.test/reset-password?token=abc")
	}()
	select {
	case err := <-sent:
		if err == nil {
			t.Error("the send was reported as done")
		}
	case <-time.After(5 * time.Second):
		t.Error("the send is still waiting")
	}
}

func TestTheStartupLogNeverSaysResetLinksAreShown(t *testing.T) {
	development, production := ResetLinkNotice(true), ResetLinkNotice(false)
	for _, notice := range []string{development, production} {
		if strings.Contains(notice, "show") {
			t.Errorf("no page shows a reset link, but the log says %q", notice)
		}
	}
	if !strings.Contains(development, "written to this log") || strings.Contains(production, "written to this log") {
		t.Errorf("links are logged only in development; development says %q, production %q", development, production)
	}
}
