// Package ossmigration moves verified legacy media without deleting the source files.
package ossmigration

import (
	"context"
	"errors"
	"io"
	"maps"
	"os"
	"regexp"
	"slices"
	"strings"

	d "server-greate/internal/domain/runtime"
)

var idPattern = regexp.MustCompile(`^[a-f0-9]{32}$`)
var ownerPattern = regexp.MustCompile(`^[a-zA-Z0-9_-]+$`)

type Repository interface {
	ProjectOwners(context.Context, string) (map[string]string, error)
	LegacyMediaPage(context.Context, string, string, string) ([]d.Job, error)
	AttachObjectKey(context.Context, d.Job, string) (bool, error)
}
type Media interface {
	Save(context.Context, d.Job, []byte) (string, error)
}
type Exports interface {
	Save(context.Context, string, string, string, []byte) error
	Open(context.Context, string, string, string) (io.ReadSeekCloser, error)
}
type Options struct {
	MediaDir, ExportDir, Project string
	Apply                        bool
}
type Event struct {
	Project string `json:"project,omitempty"`
	Kind    string `json:"kind"`
	ID      string `json:"id,omitempty"`
	Status  string `json:"status"`
	Reason  string `json:"reason,omitempty"`
}
type Summary struct {
	Apply    bool `json:"apply"`
	Ready    int  `json:"ready"`
	Migrated int  `json:"migrated"`
	Skipped  int  `json:"skipped"`
	Missing  int  `json:"missing"`
	Failed   int  `json:"failed"`
}
type Service struct {
	repo    Repository
	media   Media
	exports Exports
}

// New wires the migration use case to the project database and optional upload adapters.
func New(repo Repository, media Media, exports Exports) *Service {
	return &Service{repo, media, exports}
}

// Run checks local artifacts and publishes only when the caller explicitly enables writes.
func (s *Service) Run(ctx context.Context, o Options, emit func(Event)) (Summary, error) {
	summary := Summary{Apply: o.Apply}
	if o.Project != "" && !idPattern.MatchString(o.Project) {
		return summary, errors.New("invalid project ID")
	}
	if o.Apply && (s.media == nil || s.exports == nil) {
		return summary, errors.New("missing OSS adapters")
	}
	owners, err := s.repo.ProjectOwners(ctx, o.Project)
	if err != nil {
		return summary, errors.New("cannot read project ownership")
	}
	if o.Project != "" && owners[o.Project] == "" {
		return summary, errors.New("active project not found")
	}
	media, err := os.OpenRoot(o.MediaDir)
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		return summary, errors.New("cannot read media directory")
	}
	if media != nil {
		defer media.Close()
	}
	exports, err := os.OpenRoot(o.ExportDir)
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		return summary, errors.New("cannot read export directory")
	}
	if exports != nil {
		defer exports.Close()
	}

	report := func(e Event) {
		switch e.Status {
		case "ready":
			summary.Ready++
		case "migrated":
			summary.Migrated++
		case "skipped":
			summary.Skipped++
		case "missing":
			summary.Missing++
		default:
			summary.Failed++
		}
		if emit != nil {
			emit(e)
		}
	}
	if exports == nil {
		report(Event{Kind: "html", Status: "missing", Reason: "export_directory_missing"})
	}
	for _, pid := range slices.Sorted(maps.Keys(owners)) {
		if err = ctx.Err(); err != nil {
			return summary, err
		}
		owner := owners[pid]
		if o.Project != "" && pid != o.Project {
			continue
		}
		if !idPattern.MatchString(pid) || !ownerPattern.MatchString(owner) {
			report(Event{Kind: "project", Status: "failed", Reason: "invalid_project_or_owner"})
			continue
		}
		after := ""
		for {
			jobs, err := s.repo.LegacyMediaPage(ctx, owner, pid, after)
			if err != nil {
				return summary, errors.New("cannot read media jobs")
			}
			if len(jobs) == 0 {
				break
			}
			for _, j := range jobs {
				if err = ctx.Err(); err != nil {
					return summary, err
				}
				if j.ID <= after || j.ProjectID != pid || j.Owner != owner || j.Status != d.Succeeded || (j.Kind != d.Image && j.Kind != d.Video) {
					return summary, errors.New("unexpected media job scope")
				}
				after = j.ID
				status, reason := s.migrateMedia(ctx, media, j, o.Apply)
				report(Event{Project: pid, Kind: j.Kind, ID: j.ID, Status: status, Reason: reason})
			}
		}
		if exports != nil {
			if err = s.scanExports(ctx, exports, owner, pid, o.Apply, report); err != nil {
				return summary, err
			}
		}
	}
	return summary, ctx.Err()
}

// scanExports limits local HTML enumeration to a database-owned directory and generated IDs.
func (s *Service) scanExports(ctx context.Context, root *os.Root, owner, pid string, apply bool, report func(Event)) error {
	info, err := root.Lstat(pid)
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	if err != nil || !info.IsDir() {
		report(Event{Project: pid, Kind: "html", Status: "failed", Reason: "invalid_project_directory"})
		return nil
	}
	sub, err := root.OpenRoot(pid)
	if err != nil {
		return errors.New("cannot open project export directory")
	}
	defer sub.Close()
	dir, err := sub.Open(".")
	if err != nil {
		return errors.New("cannot scan project exports")
	}
	entries, err := dir.ReadDir(-1)
	dir.Close()
	if err != nil {
		return errors.New("cannot list project exports")
	}
	for _, entry := range entries {
		if err = ctx.Err(); err != nil {
			return err
		}
		id, ok := strings.CutSuffix(entry.Name(), ".html")
		if !ok || !idPattern.MatchString(id) {
			continue
		}
		status, reason := s.migrateExport(ctx, sub, owner, pid, id, apply)
		report(Event{Project: pid, Kind: "html", ID: id, Status: status, Reason: reason})
	}
	return nil
}
