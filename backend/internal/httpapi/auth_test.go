package httpapi

import (
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"

	"xtesla/internal/config"
)

func newAuthTestServer() *Server {
	return &Server{
		cfg: config.Config{
			WebPassword:   "test-password",
			SessionSecret: strings.Repeat("k", 32),
		},
		log:          slog.New(slog.NewTextHandler(io.Discard, nil)),
		authFailures: authFailures{entries: make(map[string]authFailure)},
	}
}

func TestLoginFormSetsSessionCookie(t *testing.T) {
	server := newAuthTestServer()
	form := url.Values{"password": {"test-password"}}
	request := httptest.NewRequest(
		http.MethodPost,
		"/api/auth/login?redirect=%2Fdrives",
		strings.NewReader(form.Encode()),
	)
	request.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	response := httptest.NewRecorder()

	server.handleLogin(response, request)

	if response.Code != http.StatusSeeOther {
		t.Fatalf("status = %d, want %d", response.Code, http.StatusSeeOther)
	}
	if location := response.Header().Get("Location"); location != "/drives" {
		t.Fatalf("location = %q, want /drives", location)
	}
	cookies := response.Result().Cookies()
	if len(cookies) != 1 || cookies[0].Name != sessionCookieName {
		t.Fatalf("unexpected cookies: %#v", cookies)
	}
	if !cookies[0].HttpOnly {
		t.Fatal("session cookie must be HttpOnly")
	}

	sessionRequest := httptest.NewRequest(http.MethodGet, "/api/vehicles", nil)
	sessionRequest.AddCookie(cookies[0])
	if !server.validSession(sessionRequest) {
		t.Fatal("session cookie should be valid")
	}
}

func TestRequireSession(t *testing.T) {
	server := newAuthTestServer()
	handler := server.requireSession(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusNoContent)
	}))

	anonymous := httptest.NewRecorder()
	handler.ServeHTTP(anonymous, httptest.NewRequest(http.MethodGet, "/api/vehicles", nil))
	if anonymous.Code != http.StatusUnauthorized {
		t.Fatalf("anonymous status = %d, want %d", anonymous.Code, http.StatusUnauthorized)
	}

	health := httptest.NewRecorder()
	handler.ServeHTTP(health, httptest.NewRequest(http.MethodGet, "/api/health", nil))
	if health.Code != http.StatusNoContent {
		t.Fatalf("health status = %d, want %d", health.Code, http.StatusNoContent)
	}

	tampered := httptest.NewRecorder()
	request := httptest.NewRequest(http.MethodGet, "/api/vehicles", nil)
	request.AddCookie(&http.Cookie{Name: sessionCookieName, Value: "9999999999.invalid"})
	handler.ServeHTTP(tampered, request)
	if tampered.Code != http.StatusUnauthorized {
		t.Fatalf("tampered status = %d, want %d", tampered.Code, http.StatusUnauthorized)
	}
}
