package httpapi

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestAdminLoginCookieSecurityFollowsRequestScheme(t *testing.T) {
	tests := []struct {
		name           string
		requestURL     string
		forwardedProto string
		wantSecure     bool
	}{
		{name: "local HTTP", requestURL: "http://localhost/api/v1/admin/login", wantSecure: false},
		{name: "direct HTTPS", requestURL: "https://memes.example/api/v1/admin/login", wantSecure: true},
		{name: "HTTPS behind reverse proxy", requestURL: "http://backend/api/v1/admin/login", forwardedProto: "https", wantSecure: true},
		{name: "unrelated forwarded value", requestURL: "http://backend/api/v1/admin/login", forwardedProto: "http", wantSecure: false},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			admin := &Admin{Username: "admin", Password: "password", SessionSecret: "session-secret"}
			request := httptest.NewRequest(http.MethodPost, tc.requestURL, strings.NewReader(`{"username":"admin","password":"password"}`))
			request.Header.Set("Content-Type", "application/json")
			if tc.forwardedProto != "" {
				request.Header.Set("X-Forwarded-Proto", tc.forwardedProto)
			}
			recorder := httptest.NewRecorder()

			admin.handleLogin(recorder, request)

			if recorder.Code != http.StatusOK {
				t.Fatalf("login status = %d, want %d", recorder.Code, http.StatusOK)
			}
			cookies := recorder.Result().Cookies()
			if len(cookies) != 1 {
				t.Fatalf("cookie count = %d, want 1", len(cookies))
			}
			if cookies[0].Secure != tc.wantSecure {
				t.Fatalf("Secure = %t, want %t", cookies[0].Secure, tc.wantSecure)
			}
			if !cookies[0].HttpOnly {
				t.Fatal("admin session cookie must be HttpOnly")
			}
			if cookies[0].SameSite != http.SameSiteLaxMode {
				t.Fatalf("SameSite = %v, want Lax", cookies[0].SameSite)
			}
		})
	}
}
