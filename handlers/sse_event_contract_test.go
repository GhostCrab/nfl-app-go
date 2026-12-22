package handlers

import (
	"os"
	"regexp"
	"sort"
	"strings"
	"testing"
)

// Event names are a contract between the SSE handler and the dashboard's
// sse-swap attributes. An event the server sends that no sse-swap listens for is
// dropped by the browser, so the page never changes. Saving a pick did exactly
// that: user-section-updated had no listener, and the member had to reload.
func TestEverySSEEventTheServerSendsHasADashboardListener(t *testing.T) {
	handlerSrc, err := os.ReadFile("sse_handler.go")
	if err != nil {
		t.Fatal(err)
	}
	dashboard, err := os.ReadFile("../templates/dashboard.html")
	if err != nil {
		t.Fatal(err)
	}

	sent := map[string]bool{}
	for _, re := range []*regexp.Regexp{
		regexp.MustCompile(`BroadcastToAllClients\("([a-z-]+)"`),
		regexp.MustCompile(`\.send\("([a-z-]+)"`),
		regexp.MustCompile(`sendClubWeek\("([a-z-]+)"`),
	} {
		for _, m := range re.FindAllStringSubmatch(string(handlerSrc), -1) {
			sent[m[1]] = true
		}
	}
	if len(sent) == 0 {
		t.Fatal("found no broadcast event names in sse_handler.go: the scan is stale")
	}

	var missing []string
	for name := range sent {
		if !strings.Contains(string(dashboard), `sse-swap="`+name+`"`) {
			missing = append(missing, name)
		}
	}
	for _, m := range regexp.MustCompile(`sse-swap="([^"]+)"`).FindAllStringSubmatch(string(dashboard), -1) {
		if !sent[m[1]] {
			t.Errorf("templates/dashboard.html listens for %s, which the server never sends", m[1])
		}
	}
	sort.Strings(missing)
	if len(missing) > 0 {
		t.Errorf("events sent by the server with no sse-swap listener in templates/dashboard.html: %v", missing)
	}
}
