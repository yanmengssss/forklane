package app

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"
	"server-greate/internal/adapters/usercenter"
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

// TestAuthenticatedBoundary rejects forged identities and accepts only a verified cookie owner.
func TestAuthenticatedBoundary(t *testing.T) {
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch r.URL.Path {
		case "/api/v1/users/login":
			w.Write([]byte(`{"code":0,"data":{"token":"signed-token","expiresIn":3600}}`))
		case "/api/v1/users/cas/token":
			w.Write([]byte(`{"code":0,"data":{"token":"signed-token"}}`))
		case "/api/v1/users":
			if r.Header.Get("Authorization") != "Bearer signed-token" {
				w.WriteHeader(401)
				return
			}
			w.Write([]byte(`{"code":0,"data":{"userId":"account-1","name":"Writer","email":"writer@example.com"}}`))
		case "/api/v1/users/logout":
			w.Write([]byte(`{"code":0,"data":null}`))
		}
	}))
	defer upstream.Close()
	router := NewRouter(Dependencies{Auth: auth.New(usercenter.New(upstream.URL)),
		AuthWebURL: "https://user.yanmengsss.xyz", PublicOrigin: "http://127.0.0.1:5173"})
	login := httptest.NewRequest("POST", "/api/v1/auth/login", strings.NewReader(`{"email":"writer@example.com","password":"secret"}`))
	login.Host = "127.0.0.1:8080"
	response := httptest.NewRecorder()
	router.ServeHTTP(response, login)
	if response.Code != 200 || len(response.Result().Cookies()) != 1 || !response.Result().Cookies()[0].HttpOnly {
		t.Fatalf("login status=%d cookies=%v", response.Code, response.Result().Cookies())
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
	start := httptest.NewRequest("GET", "/api/v1/auth/start", nil)
	start.Host = "127.0.0.1:8080"
	startResult := httptest.NewRecorder()
	router.ServeHTTP(startResult, start)
	loginURL, err := url.Parse(startResult.Header().Get("Location"))
	if err != nil || startResult.Code != 303 || loginURL.Host != "user.yanmengsss.xyz" || loginURL.Path != "/pc/login" {
		t.Fatalf("central login redirect status=%d url=%v", startResult.Code, loginURL)
	}
	callbackURL, err := url.Parse(loginURL.Query().Get("service"))
	if err != nil || callbackURL.Host != "127.0.0.1:5173" || callbackURL.Path != "/api/v1/auth/callback" {
		t.Fatalf("invalid CAS callback: %v", callbackURL)
	}
	callbackQuery := callbackURL.Query()
	callbackQuery.Set("code", "once")
	callback := httptest.NewRequest("GET", callbackURL.Path+"?"+callbackQuery.Encode(), nil)
	callback.Host = "127.0.0.1:8080"
	callback.AddCookie(startResult.Result().Cookies()[0])
	callbackResult := httptest.NewRecorder()
	router.ServeHTTP(callbackResult, callback)
	if callbackResult.Code != 303 || callbackResult.Header().Get("Location") != "http://127.0.0.1:5173/" {
		t.Fatalf("CAS exchange failed status=%d location=%s", callbackResult.Code, callbackResult.Header().Get("Location"))
	}
	var sessionCookieFound bool
	for _, cookie := range callbackResult.Result().Cookies() {
		if cookie.Name == sessionCookie && cookie.HttpOnly && cookie.Value == "signed-token" {
			sessionCookieFound = true
		}
	}
	if !sessionCookieFound {
		t.Fatal("CAS callback did not set an HTTP-only session")
	}
	callback = httptest.NewRequest("GET", callbackURL.Path+"?"+callbackQuery.Encode(), nil)
	callback.Host = "127.0.0.1:8080"
	invalid := httptest.NewRecorder()
	router.ServeHTTP(invalid, callback)
	if invalid.Code != 400 {
		t.Fatalf("CAS callback accepted missing state cookie: %d", invalid.Code)
	}
}

// TestPublicBoundaryAndSecureCookie verifies a configured HTTPS host behind a reverse proxy.
func TestPublicBoundaryAndSecureCookie(t *testing.T) {
	router := NewRouter(Dependencies{
		Auth:       auth.New(usercenter.New("https://user.yanmengsss.xyz")),
		AuthWebURL: "https://user.yanmengsss.xyz", PublicOrigin: "https://forklane.yanmengsss.xyz",
	})
	start := httptest.NewRequest("GET", "/api/v1/auth/start", nil)
	start.Host = "forklane.yanmengsss.xyz"
	start.Header.Set("Origin", "https://forklane.yanmengsss.xyz")
	response := httptest.NewRecorder()
	router.ServeHTTP(response, start)
	if response.Code != http.StatusSeeOther || len(response.Result().Cookies()) != 1 || !response.Result().Cookies()[0].Secure {
		t.Fatalf("public login status=%d cookies=%v", response.Code, response.Result().Cookies())
	}
	loginURL, err := url.Parse(response.Header().Get("Location"))
	if err != nil || !strings.HasPrefix(loginURL.Query().Get("service"), "https://forklane.yanmengsss.xyz/api/v1/auth/callback") {
		t.Fatalf("public callback=%v", loginURL)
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
