package middleware

import (
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestPagesRefuseFramesUnlessSameOriginFramesAreOn(t *testing.T) {
	tests := []struct {
		name             string
		sameOriginFrames bool
		want             string
	}{
		{name: "default refuses every frame", want: "DENY"},
		{name: "dev same-origin frames allow the site to frame itself", sameOriginFrames: true, want: "SAMEORIGIN"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			h := SecurityHeaders(tt.sameOriginFrames)(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {}))
			rec := httptest.NewRecorder()

			h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/analytics", nil))

			if got := rec.Header().Get("X-Frame-Options"); got != tt.want {
				t.Errorf("X-Frame-Options = %q, want %q", got, tt.want)
			}
		})
	}
}
