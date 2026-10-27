package workspace

import (
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"time"
)

const StyleLifeSimulation = "life_sim"

type Project struct {
	ID            string          `json:"id"`
	Title         string          `json:"title"`
	Theme         string          `json:"theme"`
	Style         string          `json:"style"`
	Mode          string          `json:"mode"`
	Story         json.RawMessage `json:"story"`
	Positions     json.RawMessage `json:"positions"`
	RevisionID    string          `json:"revisionId"`
	LayoutVersion int64           `json:"layoutVersion"`
	EventCursor   int64           `json:"eventCursor"`
	CreatedAt     time.Time       `json:"createdAt"`
	UpdatedAt     time.Time       `json:"updatedAt"`
}
type Error struct {
	Reason               string `json:"reason"`
	Message              string `json:"-"`
	CurrentRevisionID    string `json:"currentRevisionId,omitempty"`
	CurrentLayoutVersion int64  `json:"currentLayoutVersion,omitempty"`
}

// Error returns the public domain failure message.
func (e *Error) Error() string { return e.Message }

// Fail constructs an expected domain error with a machine readable reason.
func Fail(reason, message string) error { return &Error{Reason: reason, Message: message} }

// ID creates a cryptographically random resource identifier.
func ID() string {
	b := make([]byte, 16)
	if _, err := rand.Read(b); err != nil {
		panic(err)
	}
	return hex.EncodeToString(b)
}

type Event struct {
	Sequence   int64     `json:"sequence"`
	Type       string    `json:"type"`
	RevisionID string    `json:"revisionId"`
	CreatedAt  time.Time `json:"createdAt"`
}
type EventPage struct {
	Items      []Event `json:"items"`
	NextCursor int64   `json:"nextCursor"`
	HasMore    bool    `json:"hasMore"`
}
type Issue struct {
	Code    string `json:"code"`
	NodeID  string `json:"nodeId,omitempty"`
	Message string `json:"message"`
}
type Validation struct {
	Valid    bool    `json:"valid"`
	Complete bool    `json:"complete"`
	Issues   []Issue `json:"issues"`
}
