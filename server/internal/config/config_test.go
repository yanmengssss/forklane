package config

import (
	"os"
	"path/filepath"
	"testing"
)

// TestLoadConfig validates complete custom endpoints and rejects unknown or malformed configuration.
func TestLoadConfig(t *testing.T) {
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
