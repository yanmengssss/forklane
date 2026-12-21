package main

import (
	"context"
	"errors"
	"log/slog"
	"net"
	"net/http"
	"os"
	"os/signal"
	"strings"
	"syscall"
	"time"

	"server-greate/internal/adapters/baseserver"
	generated "server-greate/internal/adapters/media"
	"server-greate/internal/app"
	"server-greate/internal/bootstrap"
	"server-greate/internal/config"
	"server-greate/internal/mcptransport"
	"server-greate/internal/service/access"
	"server-greate/internal/service/artifact"
	"server-greate/internal/service/auth"
	"server-greate/internal/service/bundle"
	"server-greate/internal/service/creative"
	export "server-greate/internal/service/export"
	"server-greate/internal/service/media"
	"server-greate/internal/service/mediaimport"
	runtime "server-greate/internal/service/runtime"
	workspace "server-greate/internal/service/workspace"
	"server-greate/internal/store/postgres"
)

// main assembles the local API with durable repositories and shuts down on process signals.
func main() {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	cfg, err := config.Load()
	if err == nil {
		err = cfg.Storage.Validate()
	}
	if err != nil {
		slog.Error("config_invalid", "error", err)
		os.Exit(1)
	}
	if config.LegacyChatEnabled() {
		if _, err = bootstrap.Model(cfg.Chat); err != nil {
			slog.Error("model_config_invalid", "error", err)
			os.Exit(1)
		}
	}
	address := os.Getenv("LISTEN_ADDR")
	if address == "" {
		address = "127.0.0.1:8080"
	}
	host, _, err := net.SplitHostPort(address)
	cluster := os.Getenv("FORKLANE_CLUSTER_MODE") == "1"
	clusterBind := cluster && (host == "0.0.0.0" || host == "::")
	if err != nil || !(host == "127.0.0.1" || host == "::1" || host == "localhost" || clusterBind) {
		slog.Error("bind_address_not_allowed")
		os.Exit(1)
	}
	pool, err := bootstrap.Open(ctx)
	if err != nil {
		slog.Error("database_start_failed", "error", err)
		os.Exit(1)
	}
	defer pool.Close()
	base := baseserver.NewStorage(cfg.Storage)
	files, err := generated.NewFiles(base, cfg.Storage.Bucket)
	if err != nil {
		slog.Error("media_storage_failed", "error", err)
		os.Exit(1)
	}
	exportFiles, err := generated.NewExportFiles(base, cfg.Storage.Bucket)
	if err != nil {
		slog.Error("export_storage_failed", "error", err)
		os.Exit(1)
	}
	projects := workspace.New(postgres.NewProjects(pool))
	runs := runtime.New(postgres.NewRuntime(pool), func(ctx context.Context, owner, id string) (string, error) {
		p, e := projects.Get(ctx, owner, id)
		return p.RevisionID, e
	})
	runs.SetImageEnabled(strings.TrimSpace(cfg.Image.Key) != "" || os.Getenv("FORKLANE_SIMULATE_IMAGES") == "1")
	runs.SetLegacyChatEnabled(config.LegacyChatEnabled())
	artifacts := artifact.New(files)
	credentials := access.New(postgres.NewAccess(pool))
	deliverables := creative.New(postgres.NewCreative(pool), projects)
	exports := export.New(projects, runs, artifacts, exportFiles).WithPlans(deliverables)
	bundles := bundle.New(projects, deliverables, runs, files, postgres.NewBundles(pool))
	imports := mediaimport.New(projects, runs, files)
	mcpDeps := mcptransport.Dependencies{Access: credentials, Projects: projects, Runtime: runs, Creative: deliverables, Exports: exports, Bundles: bundles, MediaImport: imports, Artifacts: artifacts}
	if dir := os.Getenv("FORKLANE_MCP_SKILLS_DIR"); dir != "" {
		mcpDeps.Skills.Source = os.DirFS(dir)
	}
	mcpHandler := mcptransport.NewHandler(mcpDeps)
	preview := generated.NewAudioPreviewer()
	preview.Bailian = generated.NewBailian(cfg.CosyVoice.Key, cfg.CosyVoice.WorkspaceID)
	preview.CosyVoices = cfg.CosyVoice.Voices
	preview.Presets = generated.AudioPresets{Files: files, Keys: cfg.Storage.AudioPresets}
	server := &http.Server{Addr: address, Handler: app.NewRouter(app.Dependencies{Projects: projects, Runtime: runs, Auth: auth.New(postgres.NewAccounts(pool)), PublicOrigin: cfg.Auth.PublicOrigin, Media: media.New(base, cfg.Storage.Bucket, files), Artifacts: artifacts, Exports: exports, Access: credentials, Creative: deliverables, MCP: mcpHandler, Bundles: bundles, MediaImport: imports, AudioPreview: media.NewPreview(preview, files), Ready: pool.Ping, ModelProvider: cfg.Chat.Provider, ModelName: cfg.Chat.Model}), ReadHeaderTimeout: 5 * time.Second, ReadTimeout: 60 * time.Second, IdleTimeout: 60 * time.Second}
	go func() {
		<-ctx.Done()
		shutdown, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		if err := server.Shutdown(shutdown); err != nil {
			slog.Error("server_shutdown_failed", "error", err)
		}
	}()
	slog.Info("server_started", "address", address, "mode", "local", "provider", cfg.Chat.Provider)
	if err := server.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
		slog.Error("server_failed", "error", err)
		os.Exit(1)
	}
}
