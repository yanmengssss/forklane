package agent

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"
)

// RetryableModelError marks a failed model request as safe to repeat.
type RetryableModelError struct{ Err error }

// Error returns the underlying model failure.
func (e RetryableModelError) Error() string { return e.Err.Error() }

// Unwrap exposes the underlying model failure.
func (e RetryableModelError) Unwrap() error { return e.Err }

// isRetryableModelError limits transport retries to explicitly classified failures.
func isRetryableModelError(err error) bool {
	var retryable RetryableModelError
	return errors.As(err, &retryable)
}

// waitModelRetry applies a small bounded delay while honoring task cancellation.
func waitModelRetry(ctx context.Context, attempt int) error {
	delay := time.Duration(attempt+1) * 200 * time.Millisecond
	timer := time.NewTimer(delay)
	defer timer.Stop()
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-timer.C:
		return nil
	}
}

// validateOutput isolates a faulty in-process validator from the task runner.
func validateOutput(contract OutputContract, answer string) (err error) {
	defer func() {
		if recover() != nil {
			err = errors.New("output validator panicked")
		}
	}()
	if err := contract.Validate(answer); err != nil {
		return fmt.Errorf("%s output invalid: %w", contract.Name, err)
	}
	return nil
}

// repairPrompt gives the model its original request and a bounded validation failure.
func repairPrompt(original, previous string, cause error) string {
	return bounded(original, 8192) + "\n\n上一轮回答未通过格式校验，请按原要求完整重写。校验错误：" +
		bounded(sanitizeExternal(cause.Error()), 512) + "\n上一轮回答：\n" +
		bounded(strings.TrimSpace(previous), 4096)
}
