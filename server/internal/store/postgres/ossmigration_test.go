package postgres

import (
	"encoding/json"
	"testing"

	d "server-greate/internal/domain/runtime"
)

// TestOSSMigrationScopeAndCAS verifies ownership, status, revision and result checks in a disposable schema.
func TestOSSMigrationScopeAndCAS(t *testing.T) {
	ctx, repo, _, _, owner, p := runtimeFixture(t)
	m := NewOSSMigration(repo.pool)
	owners, err := m.ProjectOwners(ctx, p.ID)
	if err != nil || len(owners) != 1 || owners[p.ID] != owner {
		t.Fatal("unexpected project scope", err)
	}
	_, err = repo.pool.Exec(ctx, `INSERT INTO fl_jobs (id,owner_id,project_id,input_revision_id,kind,status,input,result)
 SELECT lpad(n::text,32,'0'),CASE WHEN n=1 THEN 'foreign' ELSE $1 END,$2,$3,
 CASE WHEN n=2 THEN 'chat' WHEN n=3 THEN 'video' ELSE 'image' END,
 CASE WHEN n=4 THEN 'failed' ELSE 'succeeded' END,'{}'::jsonb,'{"flag":true}'::jsonb FROM generate_series(1,260) AS n`, owner, p.ID, p.RevisionID)
	if err != nil {
		t.Fatal(err)
	}
	wrong, err := m.LegacyMediaPage(ctx, "foreign", p.ID, "")
	if err != nil || len(wrong) != 0 {
		t.Fatal("project mismatch", err)
	}
	first, err := m.LegacyMediaPage(ctx, owner, p.ID, "")
	if err != nil || len(first) != 256 || first[0].Kind != d.Video || first[1].Kind != d.Image {
		t.Fatal("bad first page", len(first), err)
	}
	tail, err := m.LegacyMediaPage(ctx, owner, p.ID, first[len(first)-1].ID)
	if err != nil || len(tail) != 1 {
		t.Fatal("bad second page", len(tail), err)
	}
	original := first[0]
	for _, which := range []string{"epoch", "owner", "kind", "result", "revision"} {
		j := original
		switch which {
		case "epoch":
			j.Epoch++
		case "owner":
			j.Owner = "foreign"
		case "kind":
			j.Kind = d.Image
		case "result":
			j.Result = json.RawMessage(`{}`)
		case "revision":
			j.InputRevisionID = "old"
		}
		if ok, err := m.AttachObjectKey(ctx, j, "other"); err != nil || ok {
			t.Fatalf("%s change accepted or failed: %v", which, err)
		}
	}
	if ok, err := m.AttachObjectKey(ctx, original, "key"); err != nil || !ok {
		t.Fatal("publish", err)
	}
	if ok, err := m.AttachObjectKey(ctx, original, "other"); err != nil || ok {
		t.Fatal("duplicate", err)
	}
	current, err := repo.Job(ctx, owner, p.ID, original.ID)
	var obj struct {
		Flag      bool
		ObjectKey string
	}
	if err != nil || json.Unmarshal(current.Result, &obj) != nil || !obj.Flag || obj.ObjectKey != "key" {
		t.Fatal("metadata lost", err)
	}
	if ok, err := m.AttachObjectKey(ctx, current, "replace"); err != nil || ok {
		t.Fatal("overwrote existing key", err)
	}
	if _, err = repo.pool.Exec(ctx, "UPDATE projects SET deleted_at=now() WHERE id=$1", p.ID); err != nil {
		t.Fatal(err)
	}
	if ok, err := m.AttachObjectKey(ctx, tail[0], "deleted"); err != nil || ok {
		t.Fatal("published deleted project", err)
	}
}
