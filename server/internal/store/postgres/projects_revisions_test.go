package postgres

import (
	"encoding/json"
	s "server-greate/internal/service/workspace"
	"testing"
)

// TestRevisionRestorePreservesLayout checks immutable history, idempotent recovery and owner isolation.
func TestRevisionRestorePreservesLayout(t *testing.T) {
	ctx, _, _, svc, _, _ := runtimeFixture(t)
	p, err := svc.Create(ctx, "owner", "create", s.CreateInput{Title: "old", Story: json.RawMessage(`{"start":{"ending":true}}`)})
	if err != nil {
		t.Fatal(err)
	}
	title := "new"
	next, err := svc.Change(ctx, "owner", p.ID, "change", s.ChangeInput{BaseRevisionID: p.RevisionID, Title: &title})
	if err != nil {
		t.Fatal(err)
	}
	positioned, err := svc.Layout(ctx, "owner", p.ID, "layout", s.LayoutInput{BaseLayoutVersion: 1, Positions: json.RawMessage(`{"start":{"x":10,"y":20}}`)})
	if err != nil {
		t.Fatal(err)
	}
	input := s.RestoreInput{BaseRevisionID: next.RevisionID, RevisionID: p.RevisionID}
	restored, err := svc.Restore(ctx, "owner", p.ID, "restore", input)
	if err != nil || restored.Title != "old" || restored.LayoutVersion != positioned.LayoutVersion || string(restored.Positions) != string(positioned.Positions) {
		t.Fatalf("bad restoration: %+v %v", restored, err)
	}
	if restored.RevisionID == p.RevisionID || restored.RevisionID == next.RevisionID {
		t.Fatal("restoration rewrote history")
	}
	replay, err := svc.Restore(ctx, "owner", p.ID, "restore", input)
	if err != nil || replay.RevisionID != restored.RevisionID {
		t.Fatalf("replay: %+v %v", replay, err)
	}
	_, err = svc.Restore(ctx, "owner", p.ID, "stale", input)
	expectReason(t, err, "revision_conflict")
	_, err = svc.Restore(ctx, "other", p.ID, "foreign", input)
	expectReason(t, err, "not_found")
	items, err := svc.Revisions(ctx, "owner", p.ID)
	if err != nil || len(items) != 3 {
		t.Fatalf("history: %+v %v", items, err)
	}
}
