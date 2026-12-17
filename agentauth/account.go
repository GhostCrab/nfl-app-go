package agentauth

import (
	"context"
	"log"
	"net/http"
	"slices"
	"time"

	"nfl-app-go/middleware"
	"nfl-app-go/models"

	"github.com/gorilla/mux"
)

// accountPath is the club member's account page, which holds their
// "Connected agents" list.
const accountPath = "/account"

// connectedAgent is one row of the "Connected agents" list.
type connectedAgent struct {
	ID          string
	Name        string
	ConnectedAt string
	LastUsed    string
}

type accountPage struct {
	Title  string
	User   *models.User
	Agents []connectedAgent
}

// account shows the signed-in club member their account page. Anyone else
// signs in first and comes back here.
func (s *Server) account(w http.ResponseWriter, r *http.Request) {
	member := middleware.GetUserFromContext(r)
	if member == nil {
		http.Redirect(w, r, "/login?next="+accountPath, http.StatusSeeOther)
		return
	}
	agents, err := s.connectedAgents(r.Context(), member.ID)
	if err != nil {
		log.Printf("agentauth: list connected agents for member %d: %v", member.ID, err)
		http.Error(w, "Something went wrong loading your connected agents.", http.StatusInternalServerError)
		return
	}
	s.render(w, "account", accountPage{Title: "Account - NFL Parlay Club", User: member, Agents: agents})
}

// connectedAgents is the club member's "Connected agents" list, newest first:
// every connection whose agent can still use it, named after its agent host.
func (s *Server) connectedAgents(ctx context.Context, memberID int) ([]connectedAgent, error) {
	conns, err := s.opts.Connections.ListMemberConnections(ctx, memberID)
	if err != nil {
		return nil, err
	}
	slices.SortFunc(conns, func(a, b Connection) int { return b.IssuedAt.Compare(a.IssuedAt) })
	now := s.opts.Now()
	names := map[string]string{}
	var out []connectedAgent
	for _, c := range conns {
		if !now.Before(c.AccessExpiresAt) && !now.Before(c.RefreshExpiresAt) {
			continue // both tokens expired: the agent has to sign in again
		}
		if _, ok := names[c.ClientID]; !ok {
			client, err := s.opts.Clients.FindClient(ctx, c.ClientID)
			if err != nil {
				return nil, err
			}
			names[c.ClientID] = "An unknown agent"
			if client != nil {
				names[c.ClientID] = client.Name
			}
		}
		lastUsed := "never"
		if c.LastUsedAt != nil {
			lastUsed = pacificTime(*c.LastUsedAt)
		}
		out = append(out, connectedAgent{
			ID:          c.ID,
			Name:        names[c.ClientID],
			ConnectedAt: pacificTime(c.IssuedAt),
			LastUsed:    lastUsed,
		})
	}
	return out, nil
}

// revokeAgent ends one of the signed-in club member's agent connections. It
// answers HTMX's request with an empty row, which swaps the row out. The
// member's own browser session is untouched.
func (s *Server) revokeAgent(w http.ResponseWriter, r *http.Request) {
	member := middleware.GetUserFromContext(r)
	if member == nil {
		http.Error(w, "Sign in to revoke an agent.", http.StatusUnauthorized)
		return
	}
	id := mux.Vars(r)["id"]
	revoked, err := s.opts.Connections.RevokeMemberConnection(r.Context(), member.ID, id)
	if err != nil {
		log.Printf("agentauth: revoke connection %s for member %d: %v", id, member.ID, err)
		http.Error(w, "Something went wrong. Try again.", http.StatusInternalServerError)
		return
	}
	if !revoked {
		http.Error(w, "That agent isn't connected to your account.", http.StatusNotFound)
		return
	}
	log.Printf("agentauth: %s (member %d) revoked agent connection %s", member.Name, member.ID, id)
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(http.StatusOK)
}

// pacificTime is how the account page shows a time.
func pacificTime(t time.Time) string {
	return t.In(models.GetPacificTimeLocation()).Format("Jan 2, 2006, 3:04 PM") + " PT"
}
