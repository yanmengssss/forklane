// Command migrateoss previews legacy media and optionally publishes verified copies to OSS.
package main

import (
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"os"
	"os/signal"
	"path/filepath"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	"server-greate/internal/adapters/baseserver"
	media "server-greate/internal/adapters/media"
	"server-greate/internal/config"
	migration "server-greate/internal/service/ossmigration"
	"server-greate/internal/store/postgres"
)

// legacyDir uses the previous local storage setting without creating missing directories.
func legacyDir(env, name string) string {
	if value := os.Getenv(env); value != "" {
		return value
	}
	return filepath.Join(".run", name)
}

// options defines the migration command flags with writes disabled by default.
func options(args []string) (migration.Options, error) {
	var o migration.Options
	flags := flag.NewFlagSet("migrateoss", flag.ContinueOnError)
	flags.BoolVar(&o.Apply, "apply", false, "upload verified copies and attach object keys (default: dry run)")
	flags.StringVar(&o.Project, "project", "", "limit migration to one active project ID")
	flags.StringVar(&o.MediaDir, "media-dir", legacyDir("FORKLANE_MEDIA_DIR", "media"), "legacy image/video folder")
	flags.StringVar(&o.ExportDir, "export-dir", legacyDir("FORKLANE_EXPORT_DIR", "exports"), "legacy HTML export folder")
	if err := flags.Parse(args); err != nil {
		return o, err
	}
	if flags.NArg() != 0 || o.MediaDir == "" || o.ExportDir == "" {
		return o, errors.New("invalid migration arguments")
	}
	var emptyProject bool
	flags.Visit(func(f *flag.Flag) {
		if f.Name == "project" {
			emptyProject = o.Project == ""
		}
	})
	if emptyProject {
		return o, errors.New("empty project filter")
	}
	return o, nil
}

// run deliberately avoids bootstrap schema updates and OSS calls during a dry run.
func run(ctx context.Context, o migration.Options) error {
	url := os.Getenv("DATABASE_URL")
	if url == "" {
		return errors.New("DATABASE_URL is required")
	}
	db, err := pgxpool.ParseConfig(url)
	if err != nil {
		return errors.New("invalid database configuration")
	}
	db.ConnConfig.ConnectTimeout = 5 * time.Second
	if !o.Apply {
		db.ConnConfig.RuntimeParams["default_transaction_read_only"] = "on"
	}
	pool, err := pgxpool.NewWithConfig(ctx, db)
	if err != nil {
		return errors.New("cannot initialize PostgreSQL")
	}
	defer pool.Close()
	var images migration.Media
	var exports migration.Exports
	if o.Apply {
		cfg, err := config.Load()
		if err != nil || cfg.Storage.Validate() != nil {
			return errors.New("invalid storage configuration")
		}
		client := baseserver.NewStorage(cfg.Storage)
		images, err = media.NewFiles(client, cfg.Storage.Bucket)
		if err != nil {
			return errors.New("cannot initialize OSS media storage")
		}
		exports, err = media.NewExportFiles(client, cfg.Storage.Bucket)
		if err != nil {
			return errors.New("cannot initialize OSS export storage")
		}
	}
	svc := migration.New(postgres.NewOSSMigration(pool), images, exports)
	encoder := json.NewEncoder(os.Stdout)
	summary, err := svc.Run(ctx, o, func(e migration.Event) { _ = encoder.Encode(e) })
	if encodeErr := encoder.Encode(summary); encodeErr != nil {
		return errors.New("cannot write migration summary")
	}
	if err != nil {
		return err
	}
	if summary.Failed > 0 || summary.Missing > 0 {
		return errors.New("migration has unresolved items")
	}
	return nil
}

// main reports sanitized errors and exits unsuccessfully for incomplete migrations.
func main() {
	o, err := options(os.Args[1:])
	if errors.Is(err, flag.ErrHelp) {
		return
	}
	if err == nil {
		ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
		err = run(ctx, o)
		stop()
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}
