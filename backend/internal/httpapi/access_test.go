package httpapi

import (
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestIsAllowedRequestHost(t *testing.T) {
	tests := []struct {
		host string
		want bool
	}{
		{host: "localhost", want: true},
		{host: "localhost:8088", want: true},
		{host: "127.0.0.1:8088", want: true},
		{host: "[::1]:8088", want: true},
		{host: "tesla.example.ts.net", want: true},
		{host: "TESLA.EXAMPLE.TS.NET:8088", want: true},
		{host: "tesla.example.ts.net.", want: true},
		{host: "100.64.0.1:8088", want: true},
		{host: "100.127.255.254", want: true},
		{host: "[fd7a:115c:a1e0::1]:8088", want: true},
		{host: "192.168.1.20:8088", want: false},
		{host: "10.0.0.5:8088", want: false},
		{host: "tesla.example.com", want: false},
		{host: "100.63.255.255", want: false},
		{host: "100.128.0.1", want: false},
		{host: "[fd7a:115c:a1e1::1]:8088", want: false},
		{host: "", want: false},
	}

	for _, test := range tests {
		t.Run(test.host, func(t *testing.T) {
			if got := isAllowedRequestHost(test.host); got != test.want {
				t.Fatalf("isAllowedRequestHost(%q) = %v, want %v", test.host, got, test.want)
			}
		})
	}
}

func TestRequireAllowedHost(t *testing.T) {
	server := &Server{}
	handler := server.requireAllowedHost(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusNoContent)
	}))

	allowed := httptest.NewRecorder()
	allowedRequest := httptest.NewRequest(http.MethodGet, "http://localhost:8088/api/vehicles", nil)
	handler.ServeHTTP(allowed, allowedRequest)
	if allowed.Code != http.StatusNoContent {
		t.Fatalf("allowed status = %d, want %d", allowed.Code, http.StatusNoContent)
	}

	blocked := httptest.NewRecorder()
	blockedRequest := httptest.NewRequest(http.MethodGet, "http://192.168.1.20:8088/api/vehicles", nil)
	handler.ServeHTTP(blocked, blockedRequest)
	if blocked.Code != http.StatusForbidden {
		t.Fatalf("blocked status = %d, want %d", blocked.Code, http.StatusForbidden)
	}
}
