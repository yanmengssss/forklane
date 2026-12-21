package app

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"
	"golang.org/x/crypto/bcrypt"
	d "server-greate/internal/domain/account"
	wd "server-greate/internal/domain/workspace"
	"server-greate/internal/service/auth"
)

// TestTransportBoundary checks JSON errors, rejected origins and local readiness responses.
func TestTransportBoundary(t *testing.T) {
	router := NewRouter(Dependencies{})
	cases := []struct {
		method, path, body, host, origin string
		status                           int
	}{
		{"GET", "/api/v1/health", "", "127.0.0.1:8080", "", 200},
		{"GET", "/missing", "", "127.0.0.1:8080", "", 404},
		{"POST", "/api/v1/projects", "{", "127.0.0.1:8080", "", 401},
		{"GET", "/api/v1/projects/project/jobs/job/progress", "", "127.0.0.1:8080", "", 401},
		{"GET", "/api/v1/projects/project/jobs/job/progress/stream", "", "127.0.0.1:8080", "", 401},
		{"POST", "/api/v1/projects", "null", "127.0.0.1:8080", "", 401},
		{"POST", "/api/v1/projects", "[]", "127.0.0.1:8080", "", 401},
		{"POST", "/api/v1/projects", `"text"`, "127.0.0.1:8080", "", 401},
		{"POST", "/api/v1/projects", "{} {}", "127.0.0.1:8080", "", 401},
		{"POST", "/api/v1/projects", `{"owner":"admin"}`, "127.0.0.1:8080", "", 401},
		{"POST", "/api/v1/auth/login", "{", "127.0.0.1:8080", "", 400},
		{"GET", "/api/v1/health", "", "evil.example", "", 403},
		{"GET", "/api/v1/health", "", "127.0.0.1:8080", "https://evil.example", 403},
		{"GET", "/api/v1/health", "", "127.0.0.1:8080", "http://127.0.0.1:5173", 200},
	}
	for _, test := range cases {
		t.Run(test.method+test.path+test.host+test.body+test.origin, func(t *testing.T) {
			req := httptest.NewRequest(test.method, test.path, strings.NewReader(test.body))
			req.Host = test.host
			req.Header.Set("Origin", test.origin)
			out := httptest.NewRecorder()
			router.ServeHTTP(out, req)
			if out.Code != test.status {
				t.Fatalf("status=%d body=%s", out.Code, out.Body)
			}
			var envelope struct {
				Code int
				Data map[string]any
				Msg  string
			}
			if err := json.Unmarshal(out.Body.Bytes(), &envelope); err != nil || envelope.Code != out.Code || envelope.Data == nil {
				t.Fatalf("invalid envelope: %s", out.Body)
			}
		})
	}
}

type testAccounts struct {
	auth.Repository
	account  d.Account
	sessions map[string]bool
}

// FindAccount returns only the pre-issued test identity.
func (r *testAccounts) FindAccount(_ context.Context, email string) (d.Account, error) {
	if email != r.account.Email {
		return d.Account{}, d.ErrNotFound
	}
	return r.account, nil
}

// CreateSession tracks each browser independently by the supplied digest.
func (r *testAccounts) CreateSession(_ context.Context, _ string, _ int64, hash []byte, _ int) error {
	r.sessions[string(hash)] = true
	return nil
}

// SessionUser resolves only tokens that have not been revoked.
func (r *testAccounts) SessionUser(_ context.Context, hash []byte) (d.User, error) {
	if !r.sessions[string(hash)] {
		return d.User{}, d.ErrUnauthorized
	}
	return r.account.User, nil
}

// DeleteSession removes one test browser session.
func (r *testAccounts) DeleteSession(_ context.Context, hash []byte) error {
	delete(r.sessions, string(hash))
	return nil
}

// browserRouter configures a single issued account without external auth services.
func browserRouter(t *testing.T, origin string) *gin.Engine {
	t.Helper()
	hash, err := bcrypt.GenerateFromPassword([]byte("test-only"), bcrypt.MinCost)
	if err != nil {
		t.Fatal(err)
	}
	repo := &testAccounts{account: d.Account{User: d.User{UserID: "account-1", Email: "writer@example.com"}, PasswordHash: string(hash)}, sessions: map[string]bool{}}
	return NewRouter(Dependencies{Auth: auth.New(repo), PublicOrigin: origin})
}

// TestAuthenticatedBoundary rejects forged identities and accepts only a verified cookie owner.
func TestAuthenticatedBoundary(t *testing.T) {
	router := browserRouter(t, "http://127.0.0.1:5173")
	login := httptest.NewRequest("POST", "/api/v1/auth/login", strings.NewReader(`{"email":"writer@example.com","password":"test-only"}`))
	login.Host = "127.0.0.1:8080"
	response := httptest.NewRecorder()
	router.ServeHTTP(response, login)
	if response.Code != 200 || len(response.Result().Cookies()) != 1 || !response.Result().Cookies()[0].HttpOnly {
		t.Fatalf("login status=%d", response.Code)
	}
	request := httptest.NewRequest("GET", "/api/v1/auth/me", nil)
	request.Host = "127.0.0.1:8080"
	request.Header.Set("X-User-Id", "forged-user")
	request.AddCookie(response.Result().Cookies()[0])
	profile := httptest.NewRecorder()
	router.ServeHTTP(profile, request)
	if profile.Code != 200 || !strings.Contains(profile.Body.String(), `"userId":"account-1"`) {
		t.Fatal(profile.Body.String())
	}
	request = httptest.NewRequest("POST", "/api/v1/projects", strings.NewReader("{"))
	request.Host = "127.0.0.1:8080"
	request.AddCookie(response.Result().Cookies()[0])
	malformed := httptest.NewRecorder()
	router.ServeHTTP(malformed, request)
	if malformed.Code != 400 {
		t.Fatalf("authenticated malformed request status=%d", malformed.Code)
	}
	if strings.Contains(response.Body.String(), response.Result().Cookies()[0].Value) || strings.Contains(response.Body.String(), "password") {
		t.Fatal("login leaked credentials")
	}
	second := httptest.NewRecorder()
	login = httptest.NewRequest("POST", "/api/v1/auth/login", strings.NewReader(`{"email":" WRITER@example.com ","password":"test-only"}`))
	login.Host = request.Host
	router.ServeHTTP(second, login)
	if second.Code != 200 || len(second.Result().Cookies()) != 1 {
		t.Fatal("second login failed")
	}
	firstCookie, secondCookie := response.Result().Cookies()[0], second.Result().Cookies()[0]
	if firstCookie.Value == secondCookie.Value {
		t.Fatal("reused session")
	}
	for _, tc := range []struct {
		method, path string
		cookie       *http.Cookie
		status       int
	}{
		{"GET", "me", firstCookie, 200}, {"GET", "me", secondCookie, 200},
		{"POST", "logout", firstCookie, 200}, {"GET", "me", firstCookie, 401}, {"GET", "me", secondCookie, 200},
	} {
		req := httptest.NewRequest(tc.method, "/api/v1/auth/"+tc.path, nil)
		req.Host = request.Host
		req.AddCookie(tc.cookie)
		out := httptest.NewRecorder()
		router.ServeHTTP(out, req)
		if out.Code != tc.status {
			t.Fatalf("%s status %d", tc.path, out.Code)
		}
		if tc.path == "logout" && (len(out.Result().Cookies()) != 1 || out.Result().Cookies()[0].MaxAge >= 0) {
			t.Fatal("cookie not cleared")
		}
	}
}

// TestLoginOnly rejects unknown credentials, public issuance, legacy callbacks and local bypasses.
func TestLoginOnly(t *testing.T) {
	router := browserRouter(t, "")
	for _, tc := range []struct {
		method, path, body string
		status             int
	}{
		{"GET", "me", "", 401}, {"GET", "start", "", 404}, {"GET", "callback?code=fake", "", 404},
		{"POST", "register", "{}", 404}, {"POST", "reset", "{}", 404},
		{"POST", "login", `{"email":"new@example.com","password":"test-only"}`, 401},
		{"POST", "login", `{"email":"writer@example.com","password":"incorrect"}`, 401},
		{"POST", "login", `{"email":"writer@example.com","password":"test-only","userId":"other"}`, 400},
		{"POST", "login", `{"email":"bad","password":"test-only"}`, 400},
	} {
		req := httptest.NewRequest(tc.method, "/api/v1/auth/"+tc.path, strings.NewReader(tc.body))
		req.Host = "127.0.0.1:5193"
		req.Header.Set("X-User-Id", "account-1")
		out := httptest.NewRecorder()
		router.ServeHTTP(out, req)
		if out.Code != tc.status || len(out.Result().Cookies()) != 0 {
			t.Fatalf("%s status %d", tc.path, out.Code)
		}
	}
}

// TestPublicBoundaryAndSecureCookie verifies a configured HTTPS host behind a reverse proxy.
func TestPublicBoundaryAndSecureCookie(t *testing.T) {
	router := browserRouter(t, "https://forklane.yanmengsss.xyz")
	login := httptest.NewRequest("POST", "/api/v1/auth/login", strings.NewReader(`{"email":"writer@example.com","password":"test-only"}`))
	login.Host = "forklane.yanmengsss.xyz"
	login.Header.Set("Origin", "https://forklane.yanmengsss.xyz")
	response := httptest.NewRecorder()
	router.ServeHTTP(response, login)
	if response.Code != 200 || len(response.Result().Cookies()) != 1 || !response.Result().Cookies()[0].Secure || response.Result().Cookies()[0].SameSite != http.SameSiteLaxMode {
		t.Fatalf("public login status=%d", response.Code)
	}
	for _, denied := range []struct{ host, origin string }{
		{"evil.example", ""},
		{"forklane.yanmengsss.xyz", "https://evil.example"},
	} {
		req := httptest.NewRequest("GET", "/api/v1/health", nil)
		req.Host = denied.host
		req.Header.Set("Origin", denied.origin)
		out := httptest.NewRecorder()
		router.ServeHTTP(out, req)
		if out.Code != http.StatusForbidden {
			t.Fatalf("host=%s origin=%s status=%d", denied.host, denied.origin, out.Code)
		}
	}
}

// TestOversizeBody rejects excessive payloads without reaching the project service.
func TestOversizeBody(t *testing.T) {
	router := NewRouter(Dependencies{})
	req := httptest.NewRequest("POST", "/api/v1/auth/login", strings.NewReader(`{"email":"`+strings.Repeat("a", 4<<20)+`"}`))
	req.Host = "127.0.0.1:8080"
	out := httptest.NewRecorder()
	router.ServeHTTP(out, req)
	if out.Code != 400 {
		t.Fatalf("expected 400, got %d", out.Code)
	}
}

// TestConflictMapping preserves revision conflict details in the agreed error envelope.
func TestConflictMapping(t *testing.T) {
	out := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(out)
	failure(c, &wd.Error{Reason: "revision_conflict", Message: "refresh", CurrentRevisionID: "rev-2"})
	if out.Code != 400 || !strings.Contains(out.Body.String(), `"currentRevisionId":"rev-2"`) {
		t.Fatal(out.Body.String())
	}
}
