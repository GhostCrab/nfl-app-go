package services

import (
	"fmt"

	"nfl-app-go/models"
)

// Viewer is who picks are being shown to: a club member, a Visitor, or the
// admin in Admin Mode. The zero value is a Visitor, so a forgotten viewer sees
// the least. Viewers compare equal when they see the same picks, so one can key
// a map.
type Viewer struct {
	signedIn  bool // memberID counts only when set: 0 is a real member
	memberID  int
	adminMode bool
}

// ViewerFor is the viewer a signed-in user is, or a Visitor when user is nil.
// adminMode asks for Admin Mode, which only the admin gets: anyone else is the
// viewer they would have been without asking. user must be the request's
// authenticated identity, never built from a request parameter.
func ViewerFor(user *models.User, adminMode bool) Viewer {
	if user == nil {
		return Viewer{}
	}
	viewer := MemberViewer(user.ID)
	viewer.adminMode = adminMode && user.IsAdmin()
	return viewer
}

// MemberViewer is a club member known only by ID, such as an agent's member. It
// is never in Admin Mode. A negative ID is no member, so a Visitor.
func MemberViewer(memberID int) Viewer {
	if memberID < 0 {
		return Viewer{}
	}
	return Viewer{signedIn: true, memberID: memberID}
}

// InAdminMode reports whether the viewer is the admin in Admin Mode.
func (v Viewer) InAdminMode() bool { return v.adminMode }

// Is reports whether the viewer is this club member.
func (v Viewer) Is(memberID int) bool { return v.signedIn && v.memberID == memberID }

// String names the viewer for logs.
func (v Viewer) String() string {
	switch {
	case v.adminMode:
		return "the admin in Admin Mode"
	case v.signedIn:
		return fmt.Sprintf("member %d", v.memberID)
	default:
		return "a Visitor"
	}
}
