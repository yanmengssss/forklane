package pipeline

import (
	"context"
	"errors"
	"log"
	"time"

	d "server-greate/internal/domain/runtime"
)

type DispatchRepository interface {
	ReadyJobs(context.Context, int) ([]d.Job, error)
	ReserveDispatch(context.Context, d.Job) (d.Job, error)
	TakeDispatchMessage(context.Context) (d.DispatchMessage, error)
	FinishDispatchMessage(context.Context, d.DispatchMessage, bool) error
	RecoverExpiredJob(context.Context) (d.Job, error)
	TakeSlotRelease(context.Context) (d.SlotRelease, error)
	FinishSlotRelease(context.Context, d.SlotRelease) error
}

type Capacity interface {
	Acquire(context.Context, string, int64, string) (bool, error)
	Release(context.Context, string, int64, string) error
}

type Publisher interface {
	Send(context.Context, string, int64) error
}

type Dispatcher struct {
	repo      DispatchRepository
	capacity  Capacity
	publisher Publisher
}

// NewDispatcher assembles durable scheduling with temporary capacity reservations.
func NewDispatcher(repo DispatchRepository, capacity Capacity, publisher Publisher) *Dispatcher {
	return &Dispatcher{repo: repo, capacity: capacity, publisher: publisher}
}

// Run continually recovers expired work, admits queued jobs and publishes dispatch intents.
func (dsp *Dispatcher) Run(ctx context.Context) error {
	ticker := time.NewTicker(500 * time.Millisecond)
	defer ticker.Stop()
	for {
		if err := dsp.Tick(ctx); err != nil && !errors.Is(err, context.Canceled) {
			log.Printf("dispatcher tick failed: %v", err)
		}
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-ticker.C:
		}
	}
}

// Tick performs one bounded scheduling pass without losing jobs during a broker outage.
func (dsp *Dispatcher) Tick(ctx context.Context) error {
	for i := 0; i < 32; i++ {
		release, err := dsp.repo.TakeSlotRelease(ctx)
		if errors.Is(err, d.ErrNotFound) {
			break
		}
		if err != nil {
			return err
		}
		if err = dsp.capacity.Release(ctx, release.JobID, release.Epoch, release.Owner); err != nil {
			return err
		}
		if err = dsp.repo.FinishSlotRelease(ctx, release); err != nil {
			return err
		}
	}
	for i := 0; i < 10; i++ {
		old, err := dsp.repo.RecoverExpiredJob(ctx)
		if errors.Is(err, d.ErrNotFound) {
			break
		}
		if err != nil {
			return err
		}
		if err = dsp.capacity.Release(ctx, old.ID, old.Epoch, old.Owner); err != nil {
			log.Printf("expired capacity release failed: %v", err)
		}
	}
	candidates, err := dsp.repo.ReadyJobs(ctx, 32)
	if err != nil {
		return err
	}
	for _, candidate := range candidates {
		admitted, err := dsp.capacity.Acquire(ctx, candidate.ID, candidate.Epoch+1, candidate.Owner)
		if err != nil {
			return err
		}
		if !admitted {
			continue
		}
		_, err = dsp.repo.ReserveDispatch(ctx, candidate)
		if err != nil {
			_ = dsp.capacity.Release(ctx, candidate.ID, candidate.Epoch+1, candidate.Owner)
			if errors.Is(err, d.ErrNotFound) {
				continue
			}
			return err
		}
	}
	for i := 0; i < 32; i++ {
		msg, err := dsp.repo.TakeDispatchMessage(ctx)
		if errors.Is(err, d.ErrNotFound) {
			break
		}
		if err != nil {
			return err
		}
		sendCtx, cancel := context.WithTimeout(ctx, 5*time.Second)
		sendErr := dsp.publisher.Send(sendCtx, msg.JobID, msg.Epoch)
		cancel()
		if err = dsp.repo.FinishDispatchMessage(ctx, msg, sendErr == nil); err != nil {
			return err
		}
		if sendErr != nil {
			log.Printf("dispatch publish failed for job %s: %v", msg.JobID, sendErr)
		}
	}
	return nil
}
