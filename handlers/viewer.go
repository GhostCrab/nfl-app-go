package handlers

import (
	"net/http"

	"nfl-app-go/middleware"
	"nfl-app-go/services"
)

// viewerFromRequest is who a request shows picks to. The member is the request's
// authenticated identity. ?admin=true asks for Admin Mode, which only the admin
// gets; from anyone else it changes nothing.
func viewerFromRequest(r *http.Request) services.Viewer {
	return services.ViewerFor(middleware.GetUserFromContext(r), r.URL.Query().Get("admin") == "true")
}
