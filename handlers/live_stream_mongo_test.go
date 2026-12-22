package handlers_test

import (
	"bufio"
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"regexp"
	"strconv"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"nfl-app-go/handlers"
	"nfl-app-go/models"
	"nfl-app-go/services"
)

// Seam 3 tests for the live stream: viewers listening on the real /events
// handler while picks are saved, over real services, templates and a throwaway
// database.

// liveClub is a clubSite serving /events.
type liveClub struct {
	clubSite
	sse *handlers.SSEHandler
	url string
}

// memberHeader is the request header naming who a test's stream request is signed
// in as. The test server turns it into the authenticated identity the auth
// middleware would.
const memberHeader = "Test-Member"

// events serves the club's live updates.
func (c clubSite) events(t *testing.T) liveClub {
	t.Helper()
	sse := c.sseHandler(t)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if id, err := strconv.Atoi(r.Header.Get(memberHeader)); err == nil {
			r = signedInAs(r, id)
		}
		sse.Handle(w, r)
	}))
	t.Cleanup(server.Close)
	return liveClub{clubSite: c, sse: sse, url: server.URL}
}

// message is one server-sent event.
type message struct {
	id    int // 0 when it carries none
	event string
	data  string
}

// stream is one open connection to /events.
type stream struct {
	who      string
	messages chan message
}

// open connects to /events, at the path a page would, as a member or a visitor.
// It returns once the server has the connection.
func (c liveClub) open(t *testing.T, path string, id int) stream {
	t.Helper()
	ctx, cancel := context.WithCancel(context.Background())
	t.Cleanup(cancel)
	r, err := http.NewRequestWithContext(ctx, http.MethodGet, c.url+path, nil)
	if err != nil {
		t.Fatal(err)
	}
	who := "a visitor"
	if id != visitor {
		who = fmt.Sprintf("member %d", id)
		r.Header.Set(memberHeader, strconv.Itoa(id))
	}
	response, err := http.DefaultClient.Do(r)
	if err != nil {
		t.Fatalf("open %s as %s: %v", path, who, err)
	}
	s := stream{who: who + " on " + path, messages: make(chan message, 1000)}
	go func() {
		defer response.Body.Close()
		defer close(s.messages)
		var m message
		lines := bufio.NewScanner(response.Body)
		lines.Buffer(nil, 1<<20)
		for lines.Scan() {
			if strings.HasPrefix(lines.Text(), ":") {
				continue // a comment; the blank line after it comes through as an empty message
			}
			field, value, _ := strings.Cut(lines.Text(), ": ")
			switch field {
			case "id":
				m.id, _ = strconv.Atoi(value)
			case "event":
				m.event = value
			case "data":
				m.data = value
			case "":
				s.messages <- m
				m = message{}
			}
		}
	}()
	if first := s.next(t); first != (message{}) {
		t.Fatalf("%s: first message is %+v; want the opening comment", s.who, first)
	}
	return s
}

func (s stream) next(t *testing.T) message {
	t.Helper()
	select {
	case m, ok := <-s.messages:
		if !ok {
			t.Fatalf("%s: the stream ended", s.who)
		}
		return m
	case <-time.After(10 * time.Second):
		t.Fatalf("%s: no message", s.who)
	}
	return message{}
}

var markers atomic.Int64 // each marker is its own, so no stream stops at another's

// heard returns what a stream has been sent so far, closing marker included. A
// connection gets its messages in order, so once the marker is through, nothing
// sent before it is still to come.
func (c liveClub) heard(t *testing.T, s stream) []message {
	t.Helper()
	marker := fmt.Sprintf("marker %d", markers.Add(1))
	c.sse.BroadcastToAllClients("marker", marker)
	var got []message
	for {
		m := s.next(t)
		got = append(got, m)
		if m.data == marker {
			return got
		}
	}
}

// save stores a member's picks and hands the SSE handler the change event the
// change stream would.
func (c liveClub) save(t *testing.T, id int, picks ...models.Pick) {
	t.Helper()
	c.seedPicks(t, id, picks...)
	c.sse.HandleDatabaseChange(services.ChangeEvent{
		Collection: "weekly_picks", Operation: "replace", Season: season, Week: week, UserID: id,
	})
}

// A change that no longer says whose picks it touched, such as a deleted
// document's, is nobody's section to send.
func TestAPickChangeNamingNoMemberSendsNothing(t *testing.T) {
	live := newClubWithASundayPick(t, at(beforeSundayReveal)).events(t)
	s := live.open(t, "/events", visitor)
	live.sse.HandleDatabaseChange(services.ChangeEvent{Collection: "weekly_picks", Operation: "delete", Season: season, Week: week, UserID: -1})
	if got := live.heard(t, s); len(got) != 1 {
		t.Errorf("%s was sent %d messages before the marker; want none", s.who, len(got)-1)
	}
}

var streamURL = regexp.MustCompile(`sse-connect="([^"]*)"`)

// streamOf is the address a dashboard page opens its stream at.
func streamOf(t *testing.T, page string) string {
	t.Helper()
	m := streamURL.FindStringSubmatch(page)
	if m == nil {
		t.Fatal("the dashboard opens no stream")
	}
	return m[1]
}

// Member 0 is a real member. Each open dashboard is sent member 0's section when
// member 0 saves, with the pick in it only for a viewer who may see it: a
// Visitor is not member 0. Each stream is opened at the address that viewer's
// own dashboard page gives.
func TestMemberZerosSavedPickReachesThoseWhoMaySeeIt(t *testing.T) {
	const memberZero = 0
	now := beforeSundayReveal
	club := newClubSite(t, func() time.Time { return now })
	club.seedMember(t, memberZero, "Member Zero")
	club.seedMember(t, otherMemberID, "Member Two")
	club.seedMember(t, adminID, "Admin")
	club.seedGames(t, sundayGames(models.GameStateScheduled)[1])
	live, dashboard := club.events(t), club.dashboard(t)

	viewers := []struct {
		who        string
		id         int
		page       string
		seesBefore bool
	}{
		{"a visitor", visitor, week2, false},
		{"a visitor asking for Admin Mode", visitor, week2 + "&admin=true", false},
		{"another member", otherMemberID, week2, false},
		{"another member asking for Admin Mode", otherMemberID, week2 + "&admin=true", false},
		{"member 0", memberZero, week2, true},
		{"the admin", adminID, week2, false},
		{"the admin in Admin Mode", adminID, week2 + "&admin=true", true},
	}
	streams := make([]stream, len(viewers))
	for i, v := range viewers {
		streams[i] = live.open(t, streamOf(t, dashboardPage(t, dashboard, v.page, v.id)), v.id)
	}
	pick := memberPick(sunNYJatBUF, team("BUF"), models.PickTypeSpread, models.PickResultPending)

	for _, revealed := range []bool{false, true} {
		if revealed {
			now = afterSundayReveal
		}
		live.save(t, memberZero, pick)
		for i, v := range viewers {
			var section string
			for _, m := range live.heard(t, streams[i]) {
				if m.event == "user-section-updated" {
					section += m.data
				}
			}
			if strings.Count(section, `id="user-picks-0-2027-2"`) != 1 {
				t.Errorf("revealed %t: %s was not sent member 0's section once: %q", revealed, v.who, section)
			}
			if sees := revealed || v.seesBefore; strings.Contains(section, anyPickRow) != sees {
				t.Errorf("revealed %t: %s was sent the pick: %t; want %t", revealed, v.who, !sees, sees)
			}
			if mine := v.id == memberZero; strings.Contains(section, "MY PICKS") != mine {
				t.Errorf("revealed %t: %s is told the section is their own: %t; want %t", revealed, v.who, !mine, mine)
			}
		}
	}
}

// Asking /events for Admin Mode directly gives anyone but the admin the viewer
// they would have been.
func TestOnlyTheAdminsStreamOpensInAdminMode(t *testing.T) {
	club := newClubWithASundayPick(t, at(beforeSundayReveal))
	live := club.events(t)
	for id, sees := range map[int]bool{visitor: false, otherMemberID: false, adminID: true} {
		s := live.open(t, "/events?admin=true", id)
		live.save(t, memberID, memberPick(sunNYJatBUF, team("BUF"), models.PickTypeSpread, models.PickResultPending))
		var sent string
		for _, m := range live.heard(t, s) {
			sent += m.data
		}
		if !strings.Contains(sent, `id="user-picks-1-2027-2"`) || strings.Contains(sent, anyPickRow) != sees {
			t.Errorf("%s asking for Admin Mode was sent the hidden pick: %t; want %t", s.who, !sees, sees)
		}
	}
}

// checkConsecutive fails unless a stream's messages are numbered one after the
// other, from first.
func checkConsecutive(t *testing.T, s stream, messages []message, first int) {
	t.Helper()
	for i, m := range messages {
		if m.id != first+i {
			t.Fatalf("%s: message %d (%s) is numbered %d; want %d", s.who, i+1, m.event, m.id, first+i)
		}
	}
}

// The page takes a jump in its numbers for a lost message and refetches, so
// what other connections are sent must not use up a connection's numbers.
func TestEachConnectionHasItsOwnMessageNumbers(t *testing.T) {
	live := newClubWithASundayPick(t, at(beforeSundayReveal)).events(t)
	pick := memberPick(sunNYJatBUF, team("BUF"), models.PickTypeSpread, models.PickResultPending)
	first := live.open(t, "/events", visitor)
	live.save(t, memberID, pick)
	live.sse.SendHeartbeat()

	streams := []stream{first, live.open(t, "/events", visitor), live.open(t, "/events", memberID), live.open(t, "/events?admin=true", adminID)}
	live.save(t, memberID, pick)
	live.sse.BroadcastToAllClients("game-state-update", "a score")
	live.sse.SendHeartbeat()
	live.save(t, memberID, pick)

	for i, s := range streams {
		messages := live.heard(t, s)
		var events []string
		for _, m := range messages {
			if m.event != "marker" {
				events = append(events, m.event)
			}
		}
		want := "user-section-updated game-state-update heartbeat user-section-updated"
		if i == 0 {
			want = "user-section-updated heartbeat " + want
		}
		if got := strings.Join(events, " "); got != want {
			t.Errorf("%s was sent %s; want %s", s.who, got, want)
		}
		checkConsecutive(t, s, messages, 1)
	}
}

// stalledPage is a page that stops taking messages once it is connected, as a
// suspended phone does, until resumed.
type stalledPage struct {
	*httptest.ResponseRecorder
	connected chan struct{}
	resume    chan struct{}
	numbers   chan string
}

func (p *stalledPage) Write(b []byte) (int, error) {
	number, found := strings.CutPrefix(strings.SplitN(string(b), "\n", 2)[0], "id: ")
	if !found {
		close(p.connected)
		return len(b), nil
	}
	<-p.resume
	p.numbers <- number
	return len(b), nil
}

// A connection that falls so far behind that messages are dropped is told so by
// the jump in its numbers. The connections that kept up see no jump.
func TestADroppedMessageLeavesAGapInItsConnectionsNumbers(t *testing.T) {
	live := newClubWithASundayPick(t, at(beforeSundayReveal)).events(t)
	keptUp := live.open(t, "/events", memberID)
	page := &stalledPage{ResponseRecorder: httptest.NewRecorder(), connected: make(chan struct{}), resume: make(chan struct{}), numbers: make(chan string, 1000)}
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	go live.sse.Handle(page, httptest.NewRequest(http.MethodGet, "/events", nil).WithContext(ctx))
	<-page.connected

	const sent = 300 // more than a connection's buffer holds
	for i := 1; i <= sent; i++ {
		live.sse.BroadcastToAllClients("heartbeat", "keep-alive")
		checkConsecutive(t, keptUp, []message{keptUp.next(t)}, i)
	}
	close(page.resume)

	last := 0
	number := func() int {
		select {
		case text := <-page.numbers:
			n, err := strconv.Atoi(text)
			if err != nil {
				t.Fatalf("message number %q: %v", text, err)
			}
			return n
		case <-time.After(10 * time.Second):
			t.Fatalf("the resumed page got nothing after message %d", last)
		}
		return 0
	}
	for last < sent {
		// Once it has caught up, only a new message can show the page the gap.
		if len(page.numbers) == 0 {
			live.sse.BroadcastToAllClients("heartbeat", "keep-alive")
		}
		n := number()
		if n > last+1 {
			return // the gap
		}
		if n != last+1 {
			t.Fatalf("message %d came after %d", n, last)
		}
		last = n
	}
	t.Errorf("the resumed page was sent up to message %d with no gap, though messages were dropped", last)
}
