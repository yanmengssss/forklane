package postgres

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"testing"
	"time"

	queueadapter "server-greate/internal/adapters/queue"
	"server-greate/internal/agent"
	d "server-greate/internal/domain/runtime"
	"server-greate/internal/pipeline"
)

type fakeSlots struct{ released int }

// Acquire accepts capacity for the database dispatch integration fixture.
func (s *fakeSlots) Acquire(context.Context, string, int64, string) (bool, error) { return true, nil }

// Renew preserves capacity for the database dispatch integration fixture.
func (s *fakeSlots) Renew(context.Context, string, int64, string) error { return nil }

// Release records capacity cleanup after a task cycle finishes.
func (s *fakeSlots) Release(context.Context, string, int64, string) error { s.released++; return nil }

type fakePublisher struct{ notices []d.DispatchMessage }

// Send records the durable outbox payload rather than contacting RocketMQ.
func (p *fakePublisher) Send(_ context.Context, id string, epoch int64) error {
	p.notices = append(p.notices, d.DispatchMessage{JobID: id, Epoch: epoch})
	return nil
}

// TestDispatchOutboxAndWorker verifies PostgreSQL dispatch, deduplication and terminal cleanup.
func TestDispatchOutboxAndWorker(t *testing.T) {
	ctx, repo, svc, _, owner, project := runtimeFixture(t)
	job, err := svc.Generate(ctx, owner, project.ID, "dispatch-test", d.GenerationInput{Mode: d.Validate})
	if err != nil {
		t.Fatal(err)
	}
	slots, publisher := &fakeSlots{}, &fakePublisher{}
	dispatcher := pipeline.NewDispatcher(repo, slots, publisher)
	if err = dispatcher.Tick(ctx); err != nil {
		t.Fatal(err)
	}
	if len(publisher.notices) != 1 || publisher.notices[0].JobID != job.ID {
		t.Fatalf("notices: %+v", publisher.notices)
	}
	notice := publisher.notices[0]
	worker := pipeline.New(repo, func(ctx context.Context, job d.Job) agent.Store { return repo.AgentStore(ctx, job) }, testModel{})
	worker.SetExecutionSlots(slots)
	if err = worker.RunDispatched(ctx, notice.JobID, notice.Epoch); err != nil {
		t.Fatal(err)
	}
	if err = worker.RunDispatched(ctx, notice.JobID, notice.Epoch); err != nil {
		t.Fatal(err)
	}
	finished, err := svc.Job(ctx, owner, project.ID, job.ID)
	if err != nil || finished.Status != d.Succeeded || slots.released != 1 {
		t.Fatalf("finish: %+v, released=%d, err=%v", finished, slots.released, err)
	}
	var result map[string]json.RawMessage
	if err = json.Unmarshal(finished.Result, &result); err != nil || len(result["validation"]) == 0 {
		t.Fatalf("result: %v, %v", result, err)
	}
}

// TestDispatchExpiredEpoch verifies recovery invalidates a late MQ delivery.
func TestDispatchExpiredEpoch(t *testing.T) {
	ctx, repo, svc, _, owner, project := runtimeFixture(t)
	job, err := svc.Generate(ctx, owner, project.ID, "expired-dispatch", d.GenerationInput{Mode: d.Validate})
	if err != nil {
		t.Fatal(err)
	}
	reserved, err := repo.ReserveDispatch(ctx, job)
	if err != nil {
		t.Fatal(err)
	}
	if _, err = repo.pool.Exec(ctx, `UPDATE fl_jobs SET lease_until=now()-interval '1 second' WHERE id=$1`, job.ID); err != nil {
		t.Fatal(err)
	}
	old, err := repo.RecoverExpiredJob(ctx)
	if err != nil || old.Epoch != reserved.Epoch {
		t.Fatalf("recovery: %+v %v", old, err)
	}
	if _, err = repo.ClaimDispatched(ctx, reserved.ID, reserved.Epoch); !errors.Is(err, d.ErrNotFound) {
		t.Fatalf("stale MQ notice claimed: %v", err)
	}
	requeued, err := svc.Job(ctx, owner, project.ID, job.ID)
	if err != nil || requeued.Status != d.Queued || requeued.Epoch <= reserved.Epoch {
		t.Fatalf("requeued: %+v %v", requeued, err)
	}
}

// TestCancelledDispatchReleasesCapacity verifies a queued MQ notice cannot strand a Redis slot.
func TestCancelledDispatchReleasesCapacity(t *testing.T) {
	ctx, repo, svc, _, owner, project := runtimeFixture(t)
	job, err := svc.Generate(ctx, owner, project.ID, "cancel-dispatch", d.GenerationInput{Mode: d.Validate})
	if err != nil {
		t.Fatal(err)
	}
	reserved, err := repo.ReserveDispatch(ctx, job)
	if err != nil {
		t.Fatal(err)
	}
	if _, err = svc.Cancel(ctx, owner, project.ID, job.ID); err != nil {
		t.Fatal(err)
	}
	slots, publisher := &fakeSlots{}, &fakePublisher{}
	if err = pipeline.NewDispatcher(repo, slots, publisher).Tick(ctx); err != nil {
		t.Fatal(err)
	}
	if slots.released != 1 || len(publisher.notices) != 0 {
		t.Fatalf("cancel cleanup: released=%d notices=%d", slots.released, len(publisher.notices))
	}
	if _, err = repo.ClaimDispatched(ctx, job.ID, reserved.Epoch); !errors.Is(err, d.ErrNotFound) {
		t.Fatalf("cancelled dispatch claimed: %v", err)
	}
}

// TestDispatchRedisRocketMQPostgres verifies the complete queue path with local infrastructure.
func TestDispatchRedisRocketMQPostgres(t *testing.T) {
	redisURL, nameserver := os.Getenv("REDIS_URL"), os.Getenv("ROCKETMQ_NAMESRV")
	if redisURL == "" || nameserver == "" {
		t.Skip("REDIS_URL and ROCKETMQ_NAMESRV required")
	}
	ctx, repo, svc, _, owner, project := runtimeFixture(t)
	slots, err := queueadapter.NewSlots(ctx, redisURL, 2, 1)
	if err != nil {
		t.Fatal(err)
	}
	defer slots.Close()
	broker, err := queueadapter.NewBroker(nameserver, "forklane_test_"+time.Now().Format("150405"))
	if err != nil {
		t.Fatal(err)
	}
	defer broker.Close()
	if err = broker.StartProducer(); err != nil {
		t.Fatal(err)
	}
	if err = broker.Send(ctx, "topic-bootstrap", 0); err != nil {
		t.Fatal(err)
	}
	worker := pipeline.New(repo, func(ctx context.Context, job d.Job) agent.Store { return repo.AgentStore(ctx, job) }, testModel{})
	worker.SetExecutionSlots(slots)
	if err = broker.StartConsumer(nameserver, func(messageCtx context.Context, notice queueadapter.DispatchNotice) error {
		return worker.RunDispatched(messageCtx, notice.JobID, notice.Epoch)
	}); err != nil {
		t.Fatal(err)
	}
	job, err := svc.Generate(ctx, owner, project.ID, "full-queue", d.GenerationInput{Mode: d.Validate})
	if err != nil {
		t.Fatal(err)
	}
	if err = pipeline.NewDispatcher(repo, slots, broker).Tick(ctx); err != nil {
		t.Fatal(err)
	}
	deadline := time.Now().Add(10 * time.Second)
	for time.Now().Before(deadline) {
		current, readErr := svc.Job(ctx, owner, project.ID, job.ID)
		if readErr != nil {
			t.Fatal(readErr)
		}
		if current.Status == d.Succeeded {
			return
		}
		if current.Status == d.Failed {
			t.Fatalf("queue task failed: %+v", current)
		}
		time.Sleep(100 * time.Millisecond)
	}
	t.Fatal("Redis/RocketMQ/PostgreSQL task did not finish")
}
