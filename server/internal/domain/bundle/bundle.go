package bundle

import (
	"encoding/json"
	r "server-greate/internal/domain/runtime"
	"time"
)

const Format = "forklane-project"
const Version = 1
const MaxMediaBytes = 128 << 20

type Project struct {
	Title     string          `json:"title"`
	Theme     string          `json:"theme"`
	Style     string          `json:"style"`
	Mode      string          `json:"mode"`
	Story     json.RawMessage `json:"story"`
	Positions json.RawMessage `json:"positions"`
}

type Document struct {
	ID       string          `json:"id"`
	Kind     string          `json:"kind"`
	Content  json.RawMessage `json:"content"`
	Outdated bool            `json:"outdated"`
}

type Media struct {
	ID                  string            `json:"id"`
	Kind                string            `json:"kind"`
	Input               r.GenerationInput `json:"input"`
	DataBase64          string            `json:"dataBase64"`
	Simulated           bool              `json:"simulated,omitempty"`
	UsesSimulatedImages bool              `json:"usesSimulatedImages,omitempty"`
	CaptionsBurned      bool              `json:"captionsBurned,omitempty"`
	Outdated            bool              `json:"outdated,omitempty"`
}

type Bundle struct {
	RevisionID string            `json:"revisionId,omitempty"`
	Format     string            `json:"format"`
	Version    int               `json:"version"`
	ExportedAt time.Time         `json:"exportedAt"`
	Project    Project           `json:"project"`
	Documents  []Document        `json:"documents"`
	Media      []Media           `json:"media"`
	Selections map[string]string `json:"selections"`
	Warnings   []string          `json:"warnings"`
}
