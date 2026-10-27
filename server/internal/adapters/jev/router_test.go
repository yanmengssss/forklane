package jev

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

// TestRoute verifies the Jev choice request and its finite response mapping.
func TestRoute(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost || r.URL.RequestURI() != "/v1/systemone?x=a%2Fb" || r.Header.Get("Authorization") != "Bearer test-key" {
			t.Error("request path or credentials changed")
		}
		var input struct {
			Model     string                     `json:"model"`
			State     map[string]json.RawMessage `json:"state"`
			Questions map[string]struct {
				Type     string            `json:"type"`
				Criteria map[string]string `json:"criteria"`
			} `json:"questions"`
		}
		if err := json.NewDecoder(r.Body).Decode(&input); err != nil || input.Model != "jev-latest" || input.Questions["route"].Type != "choice" || len(input.Questions["route"].Criteria) != 6 || !strings.Contains(string(input.State["message"]), "分镜") {
			t.Errorf("invalid request: %+v %v", input, err)
		}
		w.Write([]byte(`{"answers":{"route":{"type":"choice","choice":"storyboarding","confidence":0.92}}}`))
	}))
	defer server.Close()
	route, err := New(server.URL+"/v1/systemone?x=a%2Fb", "jev-latest", "test-key", time.Second).Route(context.Background(), "请给这一节点做分镜", json.RawMessage(`{"nodeId":"start"}`))
	if err != nil || route != "storyboarding" {
		t.Fatalf("route=%q err=%v", route, err)
	}
}

// TestRouteRejectsUnknownChoice prevents provider text from becoming an arbitrary skill name.
func TestRouteRejectsUnknownChoice(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Write([]byte(`{"answers":{"route":{"type":"choice","choice":"admin"}}}`))
	}))
	defer server.Close()
	if _, err := New(server.URL, "jev-latest", "test-key", time.Second).Route(context.Background(), "hi", nil); err == nil {
		t.Fatal("unknown role accepted")
	}
}

// TestRouteRetriesTransientStatus retries Jev server failures without choosing a local role.
func TestRouteRetriesTransientStatus(t *testing.T) {
	calls := 0
	requestID := ""
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls++
		currentID := r.Header.Get("Idempotency-Key")
		if currentID == "" || requestID != "" && requestID != currentID {
			t.Error("Jev retries did not reuse the idempotency key")
		}
		requestID = currentID
		if calls < 3 {
			if calls == 1 {
				w.WriteHeader(http.StatusConflict)
				w.Write([]byte(`{"error":{"type":"idempotency_conflict"}}`))
			} else {
				w.WriteHeader(http.StatusBadGateway)
			}
			return
		}
		w.Write([]byte(`{"answers":{"route":{"type":"choice","choice":"screenplay"}}}`))
	}))
	defer server.Close()
	role, err := New(server.URL, "jev-latest", "test-key", time.Second).Route(context.Background(), "重写剧情", nil)
	if err != nil || role != "screenplay" || calls != 3 {
		t.Fatalf("transient Jev route = %q, calls=%d, err=%v", role, calls, err)
	}
}
