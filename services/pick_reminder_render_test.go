package services

import (
	"strings"
	"testing"
	"time"

	"nfl-app-go/models"
)

func TestPickReminderFillsInEveryField(t *testing.T) {
	kickoff := time.Date(2026, 12, 20, 21, 25, 0, 0, time.UTC) // 1:25 PM PT
	games := []models.Game{{Away: "SEA", Home: "LAR", Date: kickoff}}

	subject, text, html, err := renderPickReminder("Ryan", games, 1, true, "https://example.test")
	if err != nil {
		t.Fatal(err)
	}

	for label, body := range map[string]string{"subject": subject, "text": text, "html": html} {
		if strings.Contains(body, "{{") || strings.Contains(body, "}}") {
			t.Errorf("%s still has template placeholders:\n%s", label, body)
		}
	}
	for label, body := range map[string]string{"text": text, "html": html} {
		for _, want := range []string{"Ryan", "SEA @ LAR", "1:25 PM PT", "https://example.test"} {
			if !strings.Contains(body, want) {
				t.Errorf("%s is missing %q", label, want)
			}
		}
	}
}

func TestPickReminderHasNoEmoji(t *testing.T) {
	subject, text, html, err := renderPickReminder("Ryan", nil, 0, true, "https://example.test")
	if err != nil {
		t.Fatal(err)
	}
	for label, body := range map[string]string{"subject": subject, "text": text, "html": html} {
		for _, r := range body {
			if r > 0x2000 {
				t.Errorf("%s has non-text symbol %q", label, r)
				break
			}
		}
	}
}

func TestPickReminderEscapesNameInHTML(t *testing.T) {
	_, text, html, err := renderPickReminder("<b>Bob</b>", nil, 0, true, "https://example.test")
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(html, "<b>Bob</b>") {
		t.Error("html did not escape the name")
	}
	if !strings.Contains(text, "<b>Bob</b>") {
		t.Error("text should keep the name as typed")
	}
}

func TestPasswordResetFillsInEveryField(t *testing.T) {
	subject, text, html, err := renderPasswordReset("Ryan", "ryan@example.test", "https://example.test/reset-password?token=abc")
	if err != nil {
		t.Fatal(err)
	}
	for label, body := range map[string]string{"subject": subject, "text": text, "html": html} {
		if strings.Contains(body, "{{") || strings.Contains(body, "}}") {
			t.Errorf("%s still has template placeholders:\n%s", label, body)
		}
		for _, r := range body {
			if r > 0x2000 {
				t.Errorf("%s has non-text symbol %q", label, r)
				break
			}
		}
	}
	for label, body := range map[string]string{"text": text, "html": html} {
		for _, want := range []string{"Ryan", "ryan@example.test", "https://example.test/reset-password?token=abc"} {
			if !strings.Contains(body, want) {
				t.Errorf("%s is missing %q", label, want)
			}
		}
	}
}
