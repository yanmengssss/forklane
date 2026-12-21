package config

import (
	"os"
	"path/filepath"
	"testing"
)

// TestBailianConfig checks key precedence and prevents workspace values from changing the API domain.
func TestBailianConfig(t *testing.T) {
	t.Setenv("FORKLANE_LEGACY_CHAT", "0")
	t.Setenv("DASHSCOPE_WORKSPACE_ID", "")
	t.Setenv("DASHSCOPE_API_KEY", "environment")
	path := filepath.Join(t.TempDir(), "config.json")
	t.Setenv("FORKLANE_CONFIG", path)
	if err := os.WriteFile(path, []byte(`{"cosyVoice":{"key":"private","workspaceId":"ws-test","voices":{"cosyvoice-v3.5-plus-abc":"demo"}}}`), 0600); err != nil {
		t.Fatal(err)
	}
	cfg, err := Load()
	if err != nil || cfg.CosyVoice.Key != "environment" || cfg.CosyVoice.WorkspaceID != "ws-test" {
		t.Fatalf("load: %v", err)
	}
	t.Setenv("DASHSCOPE_WORKSPACE_ID", "https://host.invalid")
	if _, err := Load(); err == nil {
		t.Fatal("unexpected URL accepted")
	}
}

// TestLoadConfig validates complete custom endpoints and rejects unknown or malformed configuration.
func TestLoadConfig(t *testing.T) {
	t.Setenv("FORKLANE_LEGACY_CHAT", "1")
	path := filepath.Join(t.TempDir(), "config.json")
	t.Setenv("FORKLANE_CONFIG", path)
	cases := []struct {
		body  string
		valid bool
	}{
		{`{"chat":{"provider":"mock"}}`, false},
		{`{"chat":{"provider":"openai","endpoint":"https://example.com/custom?route=a%2Fb","model":"custom"}}`, true},
		{`{"chat":{"provider":"openai","endpoint":"https://example.com","model":""}}`, false},
		{`{"chat":{"provider":"other"}}`, false},
		{`{"chat":{"provider":"openai","endpoint":"https://user:key@example.com","model":"custom"}}`, false},
		{`{"chat":{"provider":"openai","endpoint":"https://example.com","model":"custom","timeoutSeconds":300}}`, true},
		{`{"chat":{"provider":"openai","endpoint":"https://example.com","model":"custom","timeoutSeconds":1200}}`, true},
		{`{"chat":{"provider":"openai","endpoint":"https://example.com","model":"custom","timeoutSeconds":1201}}`, false},
		{`{"chat":{"apiKey":"secret"}}`, false},
		{`{} {}`, false},
		{`null`, false},
		{`{"chat":{"provider":"openai","baseUrl":"https://xhapi.cn/v1","model":"gpt-6.1-sol"}}`, true},
		{`{"chat":{"provider":"openai","baseUrl":"https://xhapi.cn/v1?route=x","model":"test"}}`, false},
		{`{"chat":{"provider":"openai","baseUrl":"https://xhapi.cn/v1","endpoint":"https://example.com","model":"test"}}`, false},
		{`{"chat":{"provider":"openai","endpoint":"https://example.com","model":"test"},"jev":{"endpoint":"https://jevmodel.org/v1/systemone","model":"jev-latest","key":""}}`, true},
		{`{"chat":{"provider":"openai","endpoint":"https://example.com","model":"test"},"jev":{"endpoint":"https://jevmodel.org/v1/systemone","model":""}}`, false},
		{`{"chat":{"provider":"openai","endpoint":"https://example.com","model":"test"},"jev":{"endpoint":"https://user:key@jevmodel.org/v1/systemone","model":"jev-latest"}}`, false},
		{`{"chat":{"provider":"openai","endpoint":"https://example.com","model":"test"},"langfuse":{"baseUrl":"https://langfuse.example.com","publicKey":"pk-lf-test","secretKey":"sk-lf-test"}}`, true},
		{`{"chat":{"provider":"openai","endpoint":"https://example.com","model":"test"},"langfuse":{"baseUrl":"https://langfuse.example.com","publicKey":"pk-lf-test"}}`, false},
		{`{"chat":{"provider":"openai","endpoint":"https://example.com","model":"test"},"langfuse":{"baseUrl":"http://langfuse.example.com","publicKey":"pk-lf-test","secretKey":"sk-lf-test"}}`, false},
	}
	for _, tc := range cases {
		if err := os.WriteFile(path, []byte(tc.body), 0600); err != nil {
			t.Fatal(err)
		}
		_, err := Load()
		if (err == nil) != tc.valid {
			t.Fatalf("unexpected validity for %s: %v", tc.body, err)
		}
	}
}

// TestMediaOnlyConfig requires no chat provider while continuing to validate image settings.
func TestMediaOnlyConfig(t *testing.T) {
	t.Setenv("FORKLANE_LEGACY_CHAT", "0")
	path := filepath.Join(t.TempDir(), "config.json")
	t.Setenv("FORKLANE_CONFIG", path)
	if err := os.WriteFile(path, []byte(`{}`), 0600); err != nil {
		t.Fatal(err)
	}
	if _, err := Load(); err != nil {
		t.Fatalf("media-only startup rejected empty chat: %v", err)
	}
	if err := os.WriteFile(path, []byte(`{"image":{"provider":"unsupported"}}`), 0600); err != nil {
		t.Fatal(err)
	}
	if _, err := Load(); err == nil {
		t.Fatal("invalid image provider accepted")
	}
}

// TestMissingDefaultConfigFails prevents startup without an explicit real-model configuration.
func TestMissingDefaultConfigFails(t *testing.T) {
	t.Chdir(t.TempDir())
	t.Setenv("FORKLANE_CONFIG", "")
	if _, err := Load(); err == nil {
		t.Fatal("missing model configuration accepted")
	}
}

// TestIndependentKeys preserves separately configured chat, Jev and image credentials.
func TestIndependentKeys(t *testing.T) {
	path := filepath.Join(t.TempDir(), "config.json")
	t.Setenv("FORKLANE_CONFIG", path)
	if err := os.WriteFile(path, []byte(`{"chat":{"provider":"openai","baseUrl":"https://xhapi.cn/v1","model":"gpt-6.1-sol","key":"chat-test"},"jev":{"endpoint":"https://jevmodel.org/v1/systemone","model":"jev-latest","key":"jev-test"},"image":{"baseUrl":"https://xhapi.cn/v1","model":"gpt-image-2","key":"image-test"}}`), 0600); err != nil {
		t.Fatal(err)
	}
	c, err := Load()
	if err != nil {
		t.Fatal(err)
	}
	if c.Chat.Key != "chat-test" || c.Jev.Key != "jev-test" || c.Image.Key != "image-test" {
		t.Fatal("independent credentials were not preserved")
	}
}

// TestImageURL accepts a complete generations URL in the base URL setting.
func TestImageURL(t *testing.T) {
	image := Image{BaseURL: "https://xhapi.cn/v1/images/generations", Model: "gpt-image-2", Key: "test"}
	if got := image.URL(); got != image.BaseURL {
		t.Fatalf("complete image URL was extended: %q", got)
	}
	image.BaseURL = "https://xhapi.cn/v1"
	if got := image.URL(); got != "https://xhapi.cn/v1/images/generations" {
		t.Fatalf("base image URL was not extended: %q", got)
	}
	image = Image{Provider: "omniakey", BaseURL: "https://api.omniakey.com/v1", Model: "gpt-image-2.5-flare"}
	if got := image.URL(); got != "https://api.omniakey.com/v1/media/tasks" {
		t.Fatalf("OmniaKey media task URL was not extended: %q", got)
	}
}

// TestImageEditURL derives the OpenAI-compatible edits endpoint from the base URL.
func TestImageEditURL(t *testing.T) {
	cases := []struct {
		base string
		want string
	}{
		{"https://vertai.vip/v1", "https://vertai.vip/v1/images/edits"},
		{"https://vertai.vip/v1/", "https://vertai.vip/v1/images/edits"},
		{"https://vertai.vip/v1/images/generations", "https://vertai.vip/v1/images/edits"},
		{"https://vertai.vip/v1/images/edits", "https://vertai.vip/v1/images/edits"},
	}
	for _, tc := range cases {
		image := Image{Provider: "openai", BaseURL: tc.base, Model: "gpt-image-1", Key: "test"}
		if got := image.EditURL(); got != tc.want {
			t.Errorf("EditURL(%q) = %q, want %q", tc.base, got, tc.want)
		}
	}
	image := Image{Provider: "openai", Endpoint: "https://vertai.vip/v1/images/generations", Model: "m", Key: "k"}
	if got := image.EditURL(); got != "https://vertai.vip/v1/images/edits" {
		t.Errorf("explicit endpoint was not converted: %q", got)
	}
}
