package agent

import (
	"context"
	"errors"

	"server-greate/internal/domain"
)

func (a *Agent) trustedContext(frame *runFrame) error {
	if frame.ctx == nil {
		return errors.New("run context is required")
	}
	return validateTrusted(frame.trusted)
}

func (a *Agent) taskState(frame *runFrame) error {
	task, err := a.Get(frame.trusted, frame.taskID)
	if err != nil {
		return err
	}
	frame.task = task
	return nil
}

func (a *Agent) danglingToolCall(frame *runFrame) error {
	changed := false
	for i := range frame.task.Actions {
		action := &frame.task.Actions[i]
		if action.State == "started" {
			action.State = "unknown"
			action.ErrorKind = string(ToolManualReview)
			action.Error = "process stopped before tool outcome was recorded"
			changed = true
		}
	}
	if !changed {
		return nil
	}
	frame.task.Record("dangling_tool_call", "Unfinished tool action requires manual review")
	if err := a.store.Save(frame.task); err != nil {
		return err
	}
	switch frame.task.Status {
	case domain.Created, domain.Planning, domain.AwaitingApproval, domain.Running, domain.Verifying:
		return a.fail(&frame.task, errors.New("unfinished tool action requires manual review"))
	default:
		return errors.New("terminal task contains an unfinished tool action")
	}
}

// runDeadline bounds execution time without imposing a token, cost, or call quota.
func (a *Agent) runDeadline(frame *runFrame) error {
	frame.ctx, frame.cancel = context.WithTimeout(frame.ctx, a.limits.RunTimeout)
	return nil
}
