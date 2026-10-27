package runtime

import "time"

// ProgressEvent is a safe, user-facing milestone from one Agent execution.
type ProgressEvent struct {
	Sequence uint64    `json:"sequence"`
	Type     string    `json:"type"`
	Label    string    `json:"label"`
	At       time.Time `json:"at"`
}

// ProgressSnapshot combines the durable job state with its visible milestones.
type ProgressSnapshot struct {
	Status    string          `json:"status"`
	StartedAt time.Time       `json:"startedAt"`
	EndedAt   *time.Time      `json:"endedAt,omitempty"`
	Draft     string          `json:"draft,omitempty"`
	Failure   string          `json:"failure,omitempty"`
	Items     []ProgressEvent `json:"items"`
}
