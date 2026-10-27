package skills

import (
	"context"
	"strings"
	"testing"
)

// TestCatalogEmbedsSkills checks every routed role and the theme against the Agent content limit.
func TestCatalogEmbedsSkills(t *testing.T) {
	for name := range names {
		skill, err := (Catalog{}).Load(context.Background(), name)
		if err != nil || skill.Name != name || !strings.Contains(skill.Content, "Forklane 创作技能交接契约") || len(skill.Content) > 8192 {
			t.Fatalf("invalid embedded skill %s: %+v %v", name, skill, err)
		}
	}
	if _, err := (Catalog{}).Load(context.Background(), "../contract.md"); err == nil {
		t.Fatal("unknown skill accepted")
	}
}
