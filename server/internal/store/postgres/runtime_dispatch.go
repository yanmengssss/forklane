package postgres

import (
	"context"
	d "server-greate/internal/domain/runtime"
)

// ReadyJobs lists durable queued jobs without claiming them.
func (r *Runtime) ReadyJobs(ctx context.Context, limit int) ([]d.Job, error) {
	rows, err := r.pool.Query(ctx, `SELECT `+jobColumns+` FROM fl_jobs j WHERE j.status='queued' AND j.next_run_at<=now() AND EXISTS(SELECT 1 FROM projects p WHERE p.id=j.project_id AND p.deleted_at IS NULL) ORDER BY j.created_at,j.id LIMIT $1`, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	jobs := []d.Job{}
	for rows.Next() {
		job, scanErr := scanJob(rows)
		if scanErr != nil {
			return nil, scanErr
		}
		jobs = append(jobs, job)
	}
	return jobs, rows.Err()
}

// ReserveDispatch fences a queued job and records its MQ intent atomically.
func (r *Runtime) ReserveDispatch(ctx context.Context, candidate d.Job) (d.Job, error) {
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return d.Job{}, err
	}
	defer tx.Rollback(ctx)
	job, err := scanJob(tx.QueryRow(ctx, `UPDATE fl_jobs SET status='dispatching',epoch=epoch+1,lease_until=now()+interval '90 seconds',updated_at=now() WHERE id=$1 AND status='queued' AND epoch=$2 AND next_run_at<=now() AND EXISTS(SELECT 1 FROM projects p WHERE p.id=fl_jobs.project_id AND p.deleted_at IS NULL) RETURNING `+jobColumns, candidate.ID, candidate.Epoch))
	if err != nil {
		return d.Job{}, err
	}
	if _, err = tx.Exec(ctx, `INSERT INTO fl_job_outbox(job_id,epoch) VALUES($1,$2)`, job.ID, job.Epoch); err != nil {
		return d.Job{}, err
	}
	if err = recordRuntimeEvent(ctx, tx, job); err != nil {
		return d.Job{}, err
	}
	return job, tx.Commit(ctx)
}

// TakeDispatchMessage leases one unpublished MQ intent without holding a database transaction during send.
func (r *Runtime) TakeDispatchMessage(ctx context.Context) (d.DispatchMessage, error) {
	var msg d.DispatchMessage
	err := r.pool.QueryRow(ctx, `UPDATE fl_job_outbox o SET attempts=o.attempts+1,locked_until=now()+interval '30 seconds' WHERE (o.job_id,o.epoch)=(SELECT o2.job_id,o2.epoch FROM fl_job_outbox o2 JOIN fl_jobs j ON j.id=o2.job_id AND j.epoch=o2.epoch AND j.status='dispatching' AND j.lease_until>now() WHERE o2.sent_at IS NULL AND o2.next_attempt_at<=now() AND (o2.locked_until IS NULL OR o2.locked_until<now()) ORDER BY o2.created_at FOR UPDATE OF o2 SKIP LOCKED LIMIT 1) RETURNING o.job_id,o.epoch,o.attempts`).Scan(&msg.JobID, &msg.Epoch, &msg.Attempts)
	return msg, runtimeError(err)
}

// FinishDispatchMessage records a confirmed send or schedules another attempt.
func (r *Runtime) FinishDispatchMessage(ctx context.Context, msg d.DispatchMessage, sent bool) error {
	if sent {
		_, err := r.pool.Exec(ctx, `UPDATE fl_job_outbox SET sent_at=now(),locked_until=NULL WHERE job_id=$1 AND epoch=$2 AND attempts=$3`, msg.JobID, msg.Epoch, msg.Attempts)
		return err
	}
	_, err := r.pool.Exec(ctx, `UPDATE fl_job_outbox SET locked_until=NULL,next_attempt_at=now()+interval '2 seconds' WHERE job_id=$1 AND epoch=$2 AND attempts=$3`, msg.JobID, msg.Epoch, msg.Attempts)
	return err
}

// ClaimDispatched starts only the current live dispatch cycle.
func (r *Runtime) ClaimDispatched(ctx context.Context, id string, epoch int64) (d.Job, error) {
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return d.Job{}, err
	}
	defer tx.Rollback(ctx)
	job, err := scanJob(tx.QueryRow(ctx, `UPDATE fl_jobs SET status='running',attempts=attempts+1,lease_until=now()+interval '30 seconds',updated_at=now() WHERE id=$1 AND epoch=$2 AND status='dispatching' AND lease_until>now() AND EXISTS(SELECT 1 FROM projects p WHERE p.id=fl_jobs.project_id AND p.deleted_at IS NULL) RETURNING `+jobColumns, id, epoch))
	if err != nil {
		return d.Job{}, err
	}
	if err = recordRuntimeEvent(ctx, tx, job); err != nil {
		return d.Job{}, err
	}
	return job, tx.Commit(ctx)
}

// RecoverExpiredJob fences an expired dispatch or execution and makes it runnable again.
func (r *Runtime) RecoverExpiredJob(ctx context.Context) (d.Job, error) {
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return d.Job{}, err
	}
	defer tx.Rollback(ctx)
	var id string
	err = tx.QueryRow(ctx, `SELECT j.id FROM fl_jobs j JOIN projects p ON p.id=j.project_id WHERE p.deleted_at IS NULL AND j.status IN ('dispatching','running') AND j.lease_until<now() ORDER BY j.lease_until FOR UPDATE OF j SKIP LOCKED LIMIT 1`).Scan(&id)
	if err != nil {
		return d.Job{}, runtimeError(err)
	}
	old, err := scanJob(tx.QueryRow(ctx, `SELECT `+jobColumns+` FROM fl_jobs WHERE id=$1`, id))
	if err != nil {
		return d.Job{}, err
	}
	status := d.Queued
	if old.Attempts >= 3 || old.Kind == d.Image && old.Status == d.Running {
		status = d.Failed
	}
	message := ""
	if status == d.Failed {
		message = "任务多次中断，请手动重试"
	}
	if old.Kind == d.Image && old.Status == d.Running {
		message = "图片请求中断，结果不确定，请检查后手动重试"
	}
	job, err := scanJob(tx.QueryRow(ctx, `UPDATE fl_jobs SET status=$2,epoch=epoch+1,lease_until=NULL,next_run_at=now(),error=$3,updated_at=now() WHERE id=$1 RETURNING `+jobColumns, id, status, message))
	if err != nil {
		return d.Job{}, err
	}
	if _, err = tx.Exec(ctx, `DELETE FROM fl_job_outbox WHERE job_id=$1 AND epoch=$2 AND sent_at IS NULL`, id, old.Epoch); err != nil {
		return d.Job{}, err
	}
	if err = recordRuntimeEvent(ctx, tx, job); err != nil {
		return d.Job{}, err
	}
	return old, tx.Commit(ctx)
}

// TakeSlotRelease reads one cancelled dispatch reservation awaiting Redis cleanup.
func (r *Runtime) TakeSlotRelease(ctx context.Context) (d.SlotRelease, error) {
	var release d.SlotRelease
	err := r.pool.QueryRow(ctx, `SELECT job_id,epoch,owner_id FROM fl_job_slot_releases ORDER BY created_at FOR UPDATE SKIP LOCKED LIMIT 1`).Scan(&release.JobID, &release.Epoch, &release.Owner)
	return release, runtimeError(err)
}

// FinishSlotRelease removes a cleanup request after its Redis reservation is gone.
func (r *Runtime) FinishSlotRelease(ctx context.Context, release d.SlotRelease) error {
	_, err := r.pool.Exec(ctx, `DELETE FROM fl_job_slot_releases WHERE job_id=$1 AND epoch=$2`, release.JobID, release.Epoch)
	return err
}
