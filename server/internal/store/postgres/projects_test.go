package postgres

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"sync"
	"testing"

	"github.com/jackc/pgx/v5/pgxpool"
	d "server-greate/internal/domain/workspace"
	s "server-greate/internal/service/workspace"
)

// testProjects builds a PostgreSQL backed test service when DATABASE_URL is configured.
func testProjects(t *testing.T) *s.Service {
	t.Helper()
	url := os.Getenv("DATABASE_URL")
	if url == "" {
		t.Skip("DATABASE_URL required for PostgreSQL integration test")
	}
	ctx := context.Background()
	admin, err := pgxpool.New(ctx, url)
	if err != nil {
		t.Fatal(err)
	}
	schema := "test_projects_" + d.ID()
	if _, err = admin.Exec(ctx, "CREATE SCHEMA "+schema); err != nil {
		admin.Close()
		t.Fatal(err)
	}
	config, err := pgxpool.ParseConfig(url)
	if err != nil {
		t.Fatal(err)
	}
	config.ConnConfig.RuntimeParams["search_path"] = schema
	pool, err := pgxpool.NewWithConfig(ctx, config)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		pool.Close()
		admin.Exec(context.Background(), "DROP SCHEMA "+schema+" CASCADE")
		admin.Close()
	})
	sql, err := os.ReadFile("../../../migrations/001_projects.sql")
	if err != nil {
		t.Fatal(err)
	}
	if _, err = pool.Exec(ctx, string(sql)); err != nil {
		t.Fatal(err)
	}
	return s.New(NewProjects(pool))
}

// expectReason asserts the expected domain error reason.
func expectReason(t *testing.T, err error, reason string) {
	t.Helper()
	var target *d.Error
	if !errors.As(err, &target) || target.Reason != reason {
		t.Fatalf("expected %s got %v", reason, err)
	}
}

// TestProjectsCASIdempotencyAndOwnership checks revision isolation, replay, owner boundaries and layout events against PostgreSQL.
func TestProjectsCASIdempotencyAndOwnership(t *testing.T) {
	svc := testProjects(t)
	ctx := context.Background()
	owner := "test-" + d.ID()
	input := s.CreateInput{Title: "original", Story: json.RawMessage(`{"start":{"ending":true,"custom":"kept"}}`)}
	p, err := svc.Create(ctx, owner, "create", input)
	if err != nil {
		t.Fatal(err)
	}
	replay, err := svc.Create(ctx, owner, "create", input)
	if err != nil || replay.ID != p.ID {
		t.Fatalf("creation not idempotent: %v", err)
	}
	input.Title = "different"
	_, err = svc.Create(ctx, owner, "create", input)
	expectReason(t, err, "idempotency_conflict")
	_, err = svc.Get(ctx, "another-owner", p.ID)
	expectReason(t, err, "not_found")
	title := "changed"
	change := s.ChangeInput{BaseRevisionID: p.RevisionID, Title: &title}
	next, err := svc.Change(ctx, owner, p.ID, "change", change)
	if err != nil {
		t.Fatal(err)
	}
	again, err := svc.Change(ctx, owner, p.ID, "change", change)
	if err != nil || again.RevisionID != next.RevisionID {
		t.Fatalf("change not idempotent: %v", err)
	}
	_, err = svc.Change(ctx, owner, p.ID, "other-change", change)
	expectReason(t, err, "revision_conflict")
	old, err := svc.Revision(ctx, owner, p.ID, p.RevisionID)
	if err != nil || old.Title != "original" {
		t.Fatalf("immutable revision lost: %+v %v", old, err)
	}
	layout := s.LayoutInput{BaseLayoutVersion: 1, Positions: json.RawMessage(`{"start":{"x":100,"y":200}}`)}
	positioned, err := svc.Layout(ctx, owner, p.ID, "layout", layout)
	if err != nil {
		t.Fatal(err)
	}
	if positioned.RevisionID != next.RevisionID || positioned.LayoutVersion != 2 {
		t.Fatal("layout changed content revision")
	}
	_, err = svc.Layout(ctx, owner, p.ID, "other-layout", layout)
	expectReason(t, err, "layout_conflict")
	events, err := svc.Events(ctx, owner, p.ID, 0, 2)
	if err != nil || len(events.Items) != 2 || !events.HasMore {
		t.Fatalf("bad event page %+v %v", events, err)
	}
	if err = svc.Delete(ctx, owner, p.ID); err != nil {
		t.Fatal(err)
	}
	_, err = svc.Get(ctx, owner, p.ID)
	expectReason(t, err, "not_found")
}

// TestOnlyLifeSimulationCanBeSelected checks new projects and style changes at the service boundary.
func TestOnlyLifeSimulationCanBeSelected(t *testing.T) {
	svc := testProjects(t)
	ctx := context.Background()
	owner := "test-" + d.ID()
	_, err := svc.Create(ctx, owner, "", s.CreateInput{Title: "other", Style: "film"})
	expectReason(t, err, "invalid_input")
	p, err := svc.Create(ctx, owner, "", s.CreateInput{Title: "default"})
	if err != nil || p.Style != d.StyleLifeSimulation {
		t.Fatalf("wrong default style: %q %v", p.Style, err)
	}
	film := "film"
	_, err = svc.Change(ctx, owner, p.ID, "", s.ChangeInput{BaseRevisionID: p.RevisionID, Style: &film})
	expectReason(t, err, "invalid_input")
}

// TestConcurrentCreateReplay verifies concurrent identical requests create only one project.
func TestConcurrentCreateReplay(t *testing.T) {
	svc := testProjects(t)
	ctx := context.Background()
	owner := "concurrent-" + d.ID()
	var wg sync.WaitGroup
	results := make(chan d.Project, 6)
	failures := make(chan error, 6)
	for range 6 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			p, err := svc.Create(ctx, owner, "same", s.CreateInput{Title: "parallel"})
			if err != nil {
				failures <- err
			} else {
				results <- p
			}
		}()
	}
	wg.Wait()
	close(results)
	close(failures)
	for err := range failures {
		t.Fatal(err)
	}
	id := ""
	for p := range results {
		if id != "" && id != p.ID {
			t.Fatal("duplicate resources created")
		}
		id = p.ID
	}
}

// TestConcurrentChangeCAS verifies only one writer wins a shared base revision.
func TestConcurrentChangeCAS(t *testing.T) {
	svc := testProjects(t)
	ctx := context.Background()
	owner := "cas-" + d.ID()
	p, err := svc.Create(ctx, owner, "", s.CreateInput{Title: "cas"})
	if err != nil {
		t.Fatal(err)
	}
	var wg sync.WaitGroup
	errorsCh := make(chan error, 2)
	for i := range 2 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			title := []string{"first", "second"}[i]
			_, err := svc.Change(ctx, owner, p.ID, "", s.ChangeInput{BaseRevisionID: p.RevisionID, Title: &title})
			errorsCh <- err
		}()
	}
	wg.Wait()
	close(errorsCh)
	success := 0
	for err := range errorsCh {
		if err == nil {
			success++
		} else {
			expectReason(t, err, "revision_conflict")
		}
	}
	if success != 1 {
		t.Fatalf("expected one winner got %d", success)
	}
}
