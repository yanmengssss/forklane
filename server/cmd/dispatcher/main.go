package main

import (
	"context"
	"log"
	"os"
	"os/signal"
	"syscall"

	"server-greate/internal/adapters/queue"
	"server-greate/internal/bootstrap"
	"server-greate/internal/config"
	"server-greate/internal/pipeline"
	"server-greate/internal/store/postgres"
)

// main runs the PostgreSQL scheduler and RocketMQ outbox publisher.
func main() {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	redisURL, nameserver := os.Getenv("REDIS_URL"), os.Getenv("ROCKETMQ_NAMESRV")
	if redisURL == "" || nameserver == "" {
		log.Fatal("REDIS_URL and ROCKETMQ_NAMESRV are required")
	}
	limits, err := config.LoadQueueLimits()
	if err != nil {
		log.Fatal(err)
	}
	pool, err := bootstrap.Open(ctx)
	if err != nil {
		log.Fatal(err)
	}
	defer pool.Close()
	slots, err := queue.NewSlots(ctx, redisURL, limits.Global, limits.PerUser)
	if err != nil {
		log.Fatal(err)
	}
	defer slots.Close()
	broker, err := queue.NewBroker(nameserver, "forklane_jobs")
	if err != nil {
		log.Fatal(err)
	}
	if err = broker.StartProducer(); err != nil {
		log.Fatal(err)
	}
	defer broker.Close()
	dispatcher := pipeline.NewDispatcher(postgres.NewRuntime(pool), slots, broker)
	log.Print("Forklane dispatcher ready")
	if err = dispatcher.Run(ctx); err != nil && ctx.Err() == nil {
		log.Fatal(err)
	}
}
