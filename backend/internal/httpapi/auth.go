package httpapi

import (
	"crypto/hmac"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"net"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"sync"
	"time"
)

const (
	sessionCookieName  = "xtesla_session"
	sessionTTL         = 30 * 24 * time.Hour
	loginMaxFailures   = 5
	loginFailureWindow = 10 * time.Minute
	loginLockDuration  = 10 * time.Minute
)

type authFailure struct {
	first    time.Time
	count    int
	lockedAt time.Time
}

type authFailures struct {
	mu      sync.Mutex
	entries map[string]authFailure
}

func (s *Server) handleLogin(w http.ResponseWriter, r *http.Request) {
	ip := remoteIP(r)
	isForm := strings.Contains(r.Header.Get("Content-Type"), "application/x-www-form-urlencoded")
	redirectTo := safeRedirectPath(r.URL.Query().Get("redirect"))
	if wait := s.loginLockRemaining(ip); wait > 0 {
		if isForm {
			redirectLoginError(w, r, "locked", redirectTo)
			return
		}
		w.Header().Set("Retry-After", strconv.Itoa(int(wait.Seconds())+1))
		writeError(w, http.StatusTooManyRequests, "尝试次数过多，请稍后再试")
		return
	}

	var password string
	if isForm {
		if err := r.ParseForm(); err != nil {
			redirectLoginError(w, r, "bad", redirectTo)
			return
		}
		password = r.PostFormValue("password")
	} else {
		var body struct {
			Password string `json:"password"`
		}
		decoder := json.NewDecoder(http.MaxBytesReader(w, r.Body, 4096))
		if err := decoder.Decode(&body); err != nil {
			writeError(w, http.StatusBadRequest, "请求格式无效")
			return
		}
		password = body.Password
	}

	if subtle.ConstantTimeCompare([]byte(password), []byte(s.cfg.WebPassword)) != 1 {
		s.recordLoginFailure(ip)
		time.Sleep(250 * time.Millisecond)
		if isForm {
			redirectLoginError(w, r, "wrong", redirectTo)
			return
		}
		writeError(w, http.StatusUnauthorized, "密码错误")
		return
	}

	s.clearLoginFailures(ip)
	s.setSessionCookie(w, r)
	if isForm {
		http.Redirect(w, r, redirectTo, http.StatusSeeOther)
		return
	}
	writeJSON(w, http.StatusOK, map[string]bool{"authenticated": true})
}

func (s *Server) handleLogout(w http.ResponseWriter, r *http.Request) {
	http.SetCookie(w, &http.Cookie{
		Name:     sessionCookieName,
		Value:    "",
		Path:     "/",
		HttpOnly: true,
		SameSite: http.SameSiteLaxMode,
		Secure:   s.cfg.CookieSecure && isSecureRequest(r),
		MaxAge:   -1,
		Expires:  time.Unix(0, 0),
	})
	writeJSON(w, http.StatusOK, map[string]bool{"authenticated": false})
}

func (s *Server) handleSession(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, map[string]bool{
		"authenticated": s.validSession(r),
	})
}

func (s *Server) requireSession(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !strings.HasPrefix(r.URL.Path, "/api/") {
			next.ServeHTTP(w, r)
			return
		}
		switch r.URL.Path {
		case "/api/health", "/api/auth/login", "/api/auth/logout", "/api/auth/session":
			next.ServeHTTP(w, r)
			return
		}
		if !s.validSession(r) {
			writeError(w, http.StatusUnauthorized, "请先登录")
			return
		}
		next.ServeHTTP(w, r)
	})
}

func (s *Server) setSessionCookie(w http.ResponseWriter, r *http.Request) {
	expiry := time.Now().Add(sessionTTL)
	http.SetCookie(w, &http.Cookie{
		Name:     sessionCookieName,
		Value:    s.sessionToken(expiry.Unix()),
		Path:     "/",
		HttpOnly: true,
		SameSite: http.SameSiteLaxMode,
		Secure:   s.cfg.CookieSecure && isSecureRequest(r),
		Expires:  expiry,
		MaxAge:   int(sessionTTL.Seconds()),
	})
}

func (s *Server) sessionToken(expiry int64) string {
	mac := hmac.New(sha256.New, []byte(s.cfg.SessionSecret))
	_, _ = fmt.Fprintf(mac, "%d", expiry)
	signature := base64.RawURLEncoding.EncodeToString(mac.Sum(nil))
	return fmt.Sprintf("%d.%s", expiry, signature)
}

func (s *Server) validSession(r *http.Request) bool {
	cookie, err := r.Cookie(sessionCookieName)
	if err != nil {
		return false
	}
	parts := strings.Split(cookie.Value, ".")
	if len(parts) != 2 {
		return false
	}
	expiry, err := strconv.ParseInt(parts[0], 10, 64)
	if err != nil || time.Now().Unix() >= expiry {
		return false
	}
	expected := s.sessionToken(expiry)
	return hmac.Equal([]byte(cookie.Value), []byte(expected))
}

func (s *Server) loginLockRemaining(ip string) time.Duration {
	s.authFailures.mu.Lock()
	defer s.authFailures.mu.Unlock()
	entry, ok := s.authFailures.entries[ip]
	if !ok || entry.lockedAt.IsZero() {
		return 0
	}
	remaining := loginLockDuration - time.Since(entry.lockedAt)
	if remaining <= 0 {
		delete(s.authFailures.entries, ip)
		return 0
	}
	return remaining
}

func (s *Server) recordLoginFailure(ip string) {
	s.authFailures.mu.Lock()
	defer s.authFailures.mu.Unlock()

	now := time.Now()
	entry := s.authFailures.entries[ip]
	if entry.first.IsZero() || now.Sub(entry.first) > loginFailureWindow {
		entry = authFailure{first: now}
	}
	entry.count++
	if entry.count >= loginMaxFailures {
		entry.lockedAt = now
	}
	s.authFailures.entries[ip] = entry
}

func (s *Server) clearLoginFailures(ip string) {
	s.authFailures.mu.Lock()
	defer s.authFailures.mu.Unlock()
	delete(s.authFailures.entries, ip)
}

func remoteIP(r *http.Request) string {
	host, _, err := net.SplitHostPort(r.RemoteAddr)
	if err == nil {
		return host
	}
	return r.RemoteAddr
}

func isSecureRequest(r *http.Request) bool {
	if r.TLS != nil {
		return true
	}
	return strings.EqualFold(r.Header.Get("X-Forwarded-Proto"), "https")
}

func redirectLoginError(w http.ResponseWriter, r *http.Request, code, redirectTo string) {
	target := "/login?error=" + url.QueryEscape(code) +
		"&redirect=" + url.QueryEscape(redirectTo)
	http.Redirect(w, r, target, http.StatusSeeOther)
}

func safeRedirectPath(value string) string {
	value = strings.TrimSpace(value)
	if value == "" || !strings.HasPrefix(value, "/") || strings.HasPrefix(value, "//") {
		return "/"
	}
	return value
}
