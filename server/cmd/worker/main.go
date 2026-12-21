package main

import (
	"context"
	"log"
	"os"
	"os/signal"
	"server-greate/internal/adapters/baseserver"
	"server-greate/internal/adapters/jev"
	generated "server-greate/internal/adapters/media"
	queueadapter "server-greate/internal/adapters/queue"
	"server-greate/internal/agent"
	"server-greate/internal/bootstrap"
	"server-greate/internal/config"
	d "server-greate/internal/domain/runtime"
	"server-greate/internal/observability"
	"server-greate/internal/pipeline"
	runtime "server-greate/internal/service/runtime"
	workspace "server-greate/internal/service/workspace"
	"server-greate/internal/store/postgres"
	"server-greate/skills"
	"strings"
	"syscall"
	"time"
)

// main assembles the independent durable worker and handles process shutdown.
func main() {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	cfg, e := config.Load()
	if e == nil {
		e = cfg.Storage.Validate()
	}
	if e != nil {
		log.Fatal(e)
	}
	tracer, shutdownTracing, e := observability.NewLangfuse(ctx, cfg.Langfuse)
	if e != nil {
		log.Fatal(e)
	}
	defer func() {
		flushCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		if err := shutdownTracing(flushCtx); err != nil {
			log.Printf("Langfuse flush failed: %v", err)
		}
	}()
	var model agent.Model
	var router pipeline.SkillRouter
	if config.LegacyChatEnabled() {
		model, e = bootstrap.Model(cfg.Chat)
		if e != nil {
			log.Fatal(e)
		}
		model = observability.WrapModel(model, tracer, cfg.Chat.Model)
		if strings.TrimSpace(cfg.Jev.Key) == "" {
			log.Fatal("jev.key is required for legacy chat routing")
		}
		router = jev.New(cfg.Jev.Endpoint, cfg.Jev.Model, cfg.Jev.Key, time.Duration(cfg.Jev.TimeoutSeconds)*time.Second)
	}
	pool, e := bootstrap.Open(ctx)
	if e != nil {
		log.Fatal(e)
	}
	defer pool.Close()
	repo := postgres.NewRuntime(pool)
	worker := pipeline.NewWithSkills(repo, func(ctx context.Context, j d.Job) agent.Store { return repo.AgentStore(ctx, j) }, model, skills.Catalog{}, router)
	worker.SetTracer(tracer)
	files, e := generated.NewFiles(baseserver.NewStorage(cfg.Storage), cfg.Storage.Bucket)
	if e != nil {
		log.Fatal(e)
	}
	var imageGenerator pipeline.ImageGenerator = generated.NewImageGenerator(cfg.Image)
	if os.Getenv("FORKLANE_SIMULATE_IMAGES") == "1" {
		imageGenerator = generated.SimulatedImageGenerator{}
		log.Printf("Forklane image simulation enabled")
	}
	renderer := generated.NewVideoRenderer()
	renderer.Bailian = generated.NewBailian(cfg.CosyVoice.Key, cfg.CosyVoice.WorkspaceID)
	renderer.Presets = generated.AudioPresets{Files: files, Keys: cfg.Storage.AudioPresets}
	worker.SetMedia(pipeline.MediaWork{Images: imageGenerator, Videos: renderer, Files: files, Jobs: repo})
	projects := workspace.New(postgres.NewProjects(pool))
	submitter := runtime.New(repo, func(ctx context.Context, owner, id string) (string, error) {
		project, err := projects.Get(ctx, owner, id)
		return project.RevisionID, err
	})
	submitter.SetImageEnabled(strings.TrimSpace(cfg.Image.Key) != "" || os.Getenv("FORKLANE_SIMULATE_IMAGES") == "1")
	worker.SetMediaSubmitter(submitter)
	log.Printf("Forklane worker ready (provider=%s)", cfg.Chat.Provider)
	redisURL, nameserver := os.Getenv("REDIS_URL"), os.Getenv("ROCKETMQ_NAMESRV")
	if redisURL != "" || nameserver != "" {
		if redisURL == "" || nameserver == "" {
			log.Fatal("REDIS_URL and ROCKETMQ_NAMESRV must both be set")
		}
		limits, limitErr := config.LoadQueueLimits()
		if limitErr != nil {
			log.Fatal(limitErr)
		}
		slots, slotErr := queueadapter.NewSlots(ctx, redisURL, limits.Global, limits.PerUser)
		if slotErr != nil {
			log.Fatal(slotErr)
		}
		defer slots.Close()
		worker.SetExecutionSlots(slots)
		broker, brokerErr := queueadapter.NewBroker(nameserver, "forklane_jobs")
		if brokerErr != nil {
			log.Fatal(brokerErr)
		}
		defer broker.Close()
		if brokerErr = broker.StartConsumer(nameserver, func(messageCtx context.Context, notice queueadapter.DispatchNotice) error {
			return worker.RunDispatched(messageCtx, notice.JobID, notice.Epoch)
		}); brokerErr != nil {
			log.Fatal(brokerErr)
		}
		log.Printf("Forklane MQ worker ready")
		<-ctx.Done()
		return
	}
	if e = worker.Run(ctx); e != nil && ctx.Err() == nil {
		log.Fatal(e)
	}
}
