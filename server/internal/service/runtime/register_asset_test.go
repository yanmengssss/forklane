package runtime

import (
	"context"
	d "server-greate/internal/domain/runtime"
	"testing"
)

type importedAssetRepo struct{ assetTestRepo }

// RegisterImportedMedia returns the already validated job for inspection.
func (*importedAssetRepo) RegisterImportedMedia(_ context.Context, j d.Job, _ string) (d.Job, error) {
	return j, nil
}

// TestRegisterAssetKind covers a reference sheet uploaded before catalog classification.
func TestRegisterAssetKind(t *testing.T) {
	s := New(&importedAssetRepo{}, func(context.Context, string, string) (string, error) { return "revision", nil })
	for _, kind := range []string{"unclassified", "location", "prop", "character", "unknown"} {
		_, err := s.RegisterMedia(context.Background(), "owner", "project", "key", "0123456789abcdef0123456789abcdef", d.GenerationInput{Mode: d.Image, InputRevisionID: "revision", AssetID: "sheet", AssetName: "sheet", AssetKind: kind}, []byte("{}"))
		if (err != nil) != (kind == "unknown") {
			t.Fatalf("kind %q: %v", kind, err)
		}
	}
}
