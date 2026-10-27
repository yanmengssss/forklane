package postgres

import (
	"context"
	"encoding/json"
	"errors"
	"github.com/jackc/pgx/v5"
	d "server-greate/internal/domain/runtime"
)

// ChatHistory returns bounded completed turns preceding the current request within its owned conversation.
func (r *Runtime) ChatHistory(ctx context.Context, j d.Job) ([]d.Message, error) {
	rows, err := r.pool.Query(ctx, `SELECT id,conversation_id,role,content,context,run_id,created_at FROM (
 SELECT m.id,m.conversation_id,m.role,m.content,m.context,m.run_id,m.created_at FROM fl_messages m
 JOIN fl_jobs previous ON previous.id=m.run_id
 WHERE m.conversation_id=$1 AND previous.project_id=$2 AND previous.owner_id=$3
 AND previous.status='succeeded' AND previous.visible AND m.visible AND previous.id<>$4 AND m.created_at<$5
 ORDER BY m.created_at DESC,m.id DESC LIMIT 20
 ) history ORDER BY created_at,id`, j.ConversationID, j.ProjectID, j.Owner, j.ID, j.CreatedAt)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []d.Message{}
	for rows.Next() {
		var m d.Message
		if err = rows.Scan(&m.ID, &m.ConversationID, &m.Role, &m.Content, &m.Context, &m.RunID, &m.CreatedAt); err != nil {
			return nil, err
		}
		out = append(out, m)
	}
	return out, rows.Err()
}

// RoleDeliverables loads the latest validated artifact for each role from this project revision.
func (r *Runtime) RoleDeliverables(ctx context.Context, j d.Job) (map[string]json.RawMessage, error) {
	rows, err := r.pool.Query(ctx, `SELECT DISTINCT ON (result->>'roleSkill') result->>'roleSkill', result->'deliverable'
 FROM fl_jobs WHERE project_id=$1 AND owner_id=$2 AND input_revision_id=$3
 AND kind='chat' AND status='succeeded' AND visible AND id<>$4 AND created_at<$5
 AND result->>'roleSkill' IN ('story-planning','screenplay','art-direction','asset-generation','storyboarding')
 AND jsonb_typeof(result->'deliverable')='object'
 ORDER BY result->>'roleSkill', created_at DESC, id DESC`, j.ProjectID, j.Owner, j.InputRevisionID, j.ID, j.CreatedAt)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[string]json.RawMessage{}
	for rows.Next() {
		var role string
		var artifact json.RawMessage
		if err := rows.Scan(&role, &artifact); err != nil {
			return nil, err
		}
		out[role] = artifact
	}
	return out, rows.Err()
}

// ConversationMemory loads the latest visible summary from this owned conversation branch.
func (r *Runtime) ConversationMemory(ctx context.Context, j d.Job) (d.ConversationMemory, error) {
	var memory d.ConversationMemory
	var raw []byte
	err := r.pool.QueryRow(ctx, `SELECT memory.document FROM fl_conversation_memory memory
	 JOIN fl_jobs previous ON previous.id=memory.job_id
	 JOIN fl_messages reply ON reply.run_id=previous.id AND reply.role='assistant'
	 JOIN fl_messages covered ON covered.id=memory.covered_through AND covered.visible
	 WHERE memory.conversation_id=$1 AND memory.project_id=$2 AND memory.owner_id=$3
	 AND previous.status='succeeded' AND previous.visible AND reply.visible AND previous.created_at<$4 AND reply.created_at<$4
	 ORDER BY covered.created_at DESC,covered.id DESC,previous.created_at DESC LIMIT 1`, j.ConversationID, j.ProjectID, j.Owner, j.CreatedAt).Scan(&raw)
	if errors.Is(err, pgx.ErrNoRows) {
		return memory, nil
	}
	if err != nil {
		return memory, err
	}
	err = json.Unmarshal(raw, &memory)
	return memory, err
}

// MemoryMessages loads completed visible turns after a summary cursor and before the recent verbatim window.
func (r *Runtime) MemoryMessages(ctx context.Context, j d.Job, afterID string, before d.Message) ([]d.Message, error) {
	rows, err := r.pool.Query(ctx, `SELECT m.id,m.conversation_id,m.role,m.content,m.context,m.run_id,m.created_at,previous.input_revision_id
	 FROM fl_messages m JOIN fl_jobs previous ON previous.id=m.run_id
	 WHERE m.conversation_id=$1 AND previous.project_id=$2 AND previous.owner_id=$3
	 AND previous.status='succeeded' AND previous.visible AND m.visible AND previous.id<>$4
	 AND m.created_at<$5 AND (m.created_at,m.id)<($6,$7)
	 AND m.created_at<(SELECT COALESCE(MIN(blocker.created_at),$5) FROM fl_jobs blocker
	   WHERE blocker.conversation_id=$1 AND blocker.project_id=$2 AND blocker.owner_id=$3
	   AND blocker.visible AND blocker.status IN ('queued','dispatching','running') AND blocker.id<>$4 AND blocker.created_at<$5)
	 AND ($8='' OR (m.created_at,m.id)>(SELECT cursor.created_at,cursor.id FROM fl_messages cursor WHERE cursor.id=$8 AND cursor.conversation_id=$1))
	 ORDER BY m.created_at,m.id LIMIT 64`, j.ConversationID, j.ProjectID, j.Owner, j.ID, j.CreatedAt, before.CreatedAt, before.ID, afterID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []d.Message{}
	for rows.Next() {
		var m d.Message
		if err = rows.Scan(&m.ID, &m.ConversationID, &m.Role, &m.Content, &m.Context, &m.RunID, &m.CreatedAt, &m.RevisionID); err != nil {
			return nil, err
		}
		out = append(out, m)
	}
	return out, rows.Err()
}
