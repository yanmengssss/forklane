package runtime

import (
	"encoding/json"
	"fmt"
	"time"
)

const (
	Queued      = "queued"
	Dispatching = "dispatching"
	Running     = "running"
	Succeeded   = "succeeded"
	Failed      = "failed"
	Cancelled   = "cancelled"
	Chat        = "chat"
	Validate    = "validate"
	Image       = "image"
	Video       = "video"
)

type Error struct {
	Reason  string
	Message string
}

// Error returns the safe domain error message.
func (e *Error) Error() string { return e.Message }

// Fail constructs a typed runtime domain error.
func Fail(reason, message string) error { return &Error{reason, message} }

var ErrNotFound = Fail("not_found", "资源不存在")
var ErrLease = fmt.Errorf("job lease lost")

type Conversation struct {
	ID        string    `json:"id"`
	ProjectID string    `json:"projectId"`
	Owner     string    `json:"-"`
	CreatedAt time.Time `json:"createdAt"`
}
type Message struct {
	ID             string          `json:"id"`
	ConversationID string          `json:"conversationId"`
	Role           string          `json:"role"`
	Content        string          `json:"content"`
	Context        json.RawMessage `json:"context"`
	RunID          string          `json:"runId"`
	CreatedAt      time.Time       `json:"createdAt"`
	Restorable     bool            `json:"restorable"`
	RevisionID     string          `json:"-"`
}
type Job struct {
	EffectiveRevisionID string          `json:"effectiveRevisionId,omitempty"`
	Outdated            bool            `json:"outdated,omitempty"`
	Request             json.RawMessage `json:"-"`
	ID                  string          `json:"id"`
	ProjectID           string          `json:"projectId"`
	Owner               string          `json:"-"`
	ConversationID      string          `json:"conversationId,omitempty"`
	InputRevisionID     string          `json:"inputRevisionId"`
	Kind                string          `json:"kind"`
	Status              string          `json:"status"`
	Input               json.RawMessage `json:"input"`
	Result              json.RawMessage `json:"result"`
	Error               string          `json:"error,omitempty"`
	Epoch               int64           `json:"epoch"`
	Attempts            int             `json:"attempts"`
	CreatedAt           time.Time       `json:"createdAt"`
	UpdatedAt           time.Time       `json:"updatedAt"`
}

type DispatchMessage struct {
	JobID    string
	Epoch    int64
	Attempts int
}

type SlotRelease struct {
	JobID string
	Epoch int64
	Owner string
}
type SendInput struct {
	Content string          `json:"content"`
	Context json.RawMessage `json:"context"`
}
type SendResult struct {
	Message Message `json:"message"`
	RunID   string  `json:"runId"`
}
type VideoFrame struct {
	ClipID          string `json:"clipId,omitempty"`
	DurationMs      int    `json:"durationMs,omitempty"`
	Motion          string `json:"motion,omitempty"`
	Transition      string `json:"transition,omitempty"`
	ImageJobID      string `json:"imageJobId"`
	ShotID          string `json:"shotId,omitempty"`
	Subtitle        string `json:"subtitle,omitempty"`
	DurationSeconds int    `json:"durationSeconds"`
	Speaker         string `json:"speaker,omitempty"`
	Voice           string `json:"voice,omitempty"`
	Rate            string `json:"rate,omitempty"`
	Pitch           string `json:"pitch,omitempty"`
	PauseAfterMs    int    `json:"pauseAfterMs,omitempty"`
	Volume          int    `json:"volume,omitempty"`
	HideSubtitle    bool   `json:"hideSubtitle,omitempty"`
}
type VideoAudio struct {
	Edit            *VideoEdit        `json:"edit,omitempty"`
	Mood            string            `json:"mood,omitempty"`
	Ambience        string            `json:"ambience,omitempty"`
	NarratorVoice   string            `json:"narratorVoice,omitempty"`
	CharacterVoices map[string]string `json:"characterVoices,omitempty"`
	BgmVolume       int               `json:"bgmVolume,omitempty"`
	AmbienceVolume  int               `json:"ambienceVolume,omitempty"`
	BgmMuted        bool              `json:"bgmMuted,omitempty"`
	AmbienceMuted   bool              `json:"ambienceMuted,omitempty"`
}
type GenerationInput struct {
	SourceMediaID        string       `json:"sourceMediaId,omitempty"`
	SourceDeliverableID  string       `json:"sourceDeliverableId,omitempty"`
	Mode                 string       `json:"mode"`
	InputRevisionID      string       `json:"inputRevisionId"`
	SourceJobID          string       `json:"sourceJobId,omitempty"`
	BatchID              string       `json:"batchId,omitempty"`
	AssetID              string       `json:"assetId,omitempty"`
	AssetKind            string       `json:"assetKind,omitempty"`
	AssetName            string       `json:"assetName,omitempty"`
	NodeID               string       `json:"nodeId,omitempty"`
	ShotID               string       `json:"shotId,omitempty"`
	Subtitle             string       `json:"subtitle,omitempty"`
	DurationSeconds      int          `json:"durationSeconds,omitempty"`
	Prompt               string       `json:"prompt,omitempty"`
	PreserveComposition  bool         `json:"preserveComposition,omitempty"`
	ReferenceAssetIDs    []string     `json:"referenceAssetIds,omitempty"`
	ReferenceImageJobIDs []string     `json:"referenceImageJobIds,omitempty"`
	ImageJobIDs          []string     `json:"imageJobIds,omitempty"`
	SecondsPerImage      int          `json:"secondsPerImage,omitempty"`
	Frames               []VideoFrame `json:"frames,omitempty"`
	Audio                *VideoAudio  `json:"audio,omitempty"`
}

type AssetImageLink struct {
	RevisionID string `json:"revisionId,omitempty"`
	Outdated   bool   `json:"outdated,omitempty"`
	ImageJobID string `json:"imageJobId"`
	AssetID    string `json:"assetId"`
	Kind       string `json:"kind"`
	Name       string `json:"name"`
	Prompt     string `json:"prompt"`
}

// CheckTransition validates the supported user-triggered job state changes.
func CheckTransition(from, to string) error {
	allowed := to == Cancelled && (from == Queued || from == Dispatching || from == Running) || to == Queued && (from == Failed || from == Cancelled)
	if !allowed {
		return Fail("invalid", fmt.Sprintf("不能从 %s 转为 %s", from, to))
	}
	return nil
}
