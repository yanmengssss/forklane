package bootstrap

import (
	"server-greate/internal/config"
	"testing"
)

// TestModelRequiresCredential prevents accidental fallback when real-model configuration is incomplete.
func TestModelRequiresCredential(t *testing.T) {
	c := config.Chat{Provider: "openai", Endpoint: "https://example.com/custom", Model: "test", TimeoutSeconds: 10}
	if _, err := Model(c); err == nil {
		t.Fatal("missing credential accepted")
	}
	c.Key = "test-secret"
	if _, err := Model(c); err != nil {
		t.Fatal(err)
	}
}
