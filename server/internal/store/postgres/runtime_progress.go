package postgres

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"

	"github.com/jackc/pgx/v5"
	"server-greate/internal/domain"
	d "server-greate/internal/domain/runtime"
)

// AgentEvents loads the current execution's durable events and visible draft using the Worker's scoped task ID.
func (r *Runtime) AgentEvents(ctx context.Context, job d.Job) ([]domain.Event, string, error) {
	idSource := job.Owner + "\x00" + job.ProjectID + "\x00" + fmt.Sprintf("%s-%d", job.ID, job.Epoch)
	digest := sha256.Sum256([]byte(idSource))
	taskID := hex.EncodeToString(digest[:16])
	var raw []byte
	err := r.pool.QueryRow(ctx, `SELECT document FROM fl_agent_snapshots WHERE id=$1`, taskID).Scan(&raw)
	if errors.Is(err, pgx.ErrNoRows) {
		return []domain.Event{}, "", nil
	}
	if err != nil {
		return nil, "", err
	}
	var snapshot struct {
		Events []domain.Event `json:"events"`
		Draft  string         `json:"draft"`
	}
	if err := json.Unmarshal(raw, &snapshot); err != nil {
		return nil, "", err
	}
	return snapshot.Events, snapshot.Draft, nil
}

// AppendProgress records one visible milestone only while this worker owns the live job lease.
func (r *Runtime) AppendProgress(ctx context.Context, job d.Job, kind, label string) error {
	tag, err := r.pool.Exec(ctx, `INSERT INTO fl_job_progress(job_id,epoch,type,label)
 SELECT id,epoch,$3,$4 FROM fl_jobs WHERE id=$1 AND epoch=$2 AND status='running' AND lease_until>now()`, job.ID, job.Epoch, kind, label)
	if err == nil && tag.RowsAffected() != 1 {
		return d.ErrLease
	}
	return err
}

// JobProgress reads recorded milestones or durable state transitions for an execution without Agent events.
func (r *Runtime) JobProgress(ctx context.Context, job d.Job) ([]d.ProgressEvent, error) {
	rows, err := r.pool.Query(ctx, `SELECT sequence,type,label,created_at FROM fl_job_progress WHERE job_id=$1 AND epoch=$2 ORDER BY sequence`, job.ID, job.Epoch)
	if err != nil {
		return nil, err
	}
	items := []d.ProgressEvent{}
	for rows.Next() {
		var item d.ProgressEvent
		if err = rows.Scan(&item.Sequence, &item.Type, &item.Label, &item.At); err != nil {
			break
		}
		items = append(items, item)
	}
	if err == nil {
		err = rows.Err()
	}
	rows.Close()
	if err != nil || len(items) > 0 {
		return items, err
	}
	rows, err = r.pool.Query(ctx, `SELECT sequence,status,created_at FROM fl_job_events WHERE job_id=$1 AND epoch=$2 ORDER BY sequence`, job.ID, job.Epoch)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var item d.ProgressEvent
		var status string
		if err = rows.Scan(&item.Sequence, &status, &item.At); err != nil {
			return nil, err
		}
		item.Type = "state"
		switch status {
		case d.Queued, d.Dispatching:
			item.Label = "任务已排队"
		case d.Running:
			item.Label = "任务开始执行"
		case d.Succeeded:
			item.Label = "任务已完成"
		case d.Failed:
			item.Label = "任务执行失败"
		case d.Cancelled:
			item.Label = "任务已停止"
		}
		if item.Label != "" {
			items = append(items, item)
		}
	}
	return items, rows.Err()
}
