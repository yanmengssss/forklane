package runtime

// ConversationMemory is a shared, source-linked summary of older conversation turns.
type ConversationMemory struct {
	Requirements   []MemoryFact `json:"requirements"`
	Decisions      []MemoryFact `json:"decisions"`
	OpenQuestions  []MemoryFact `json:"openQuestions"`
	CoveredThrough string       `json:"coveredThrough"`
}

// MemoryFact records one creative fact with its originating message and scope.
type MemoryFact struct {
	Text             string `json:"text"`
	SourceMessageID  string `json:"sourceMessageId"`
	Scope            string `json:"scope"`
	SourceRevisionID string `json:"sourceRevisionId,omitempty"`
}
