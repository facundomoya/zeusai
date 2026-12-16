package core

import "time"

// Outcome is how a task or a provider call ended.
type Outcome string

const (
	OutcomeOK        Outcome = "ok"
	OutcomeFailed    Outcome = "failed"
	OutcomeLimit     Outcome = "limit"
	OutcomeCancelled Outcome = "cancelled"
)

// Usage is what a task used, as far as the AI tool reports it. Zero means not reported.
type Usage struct {
	InputTokens     int
	OutputTokens    int
	PremiumRequests int // Copilot counts requests to its larger models
}

// Event records one task. Zeus saves it after every task, always.
type Event struct {
	ID           int64
	ProjectID    int64
	CreatedAt    time.Time
	Prompt       string
	TaskType     string
	Provider     string
	Model        string
	Outcome      Outcome
	Duration     time.Duration
	Usage        Usage
	FilesChanged []string
	Attachments  []string // paths only, never file contents
}

// MemoryKind classifies a curated memory.
type MemoryKind string

const (
	MemorySummary    MemoryKind = "summary"
	MemoryDecision   MemoryKind = "decision"
	MemoryConvention MemoryKind = "convention"
	MemoryNote       MemoryKind = "note"
)

// Memory is something worth recalling in later tasks of a project.
type Memory struct {
	ID        int64
	ProjectID int64
	CreatedAt time.Time
	Kind      MemoryKind
	Content   string
	EventID   int64 // zero when it did not come from a task
}

// UsageRecord is one call to a provider.
type UsageRecord struct {
	CreatedAt time.Time
	Provider  string
	Model     string
	Outcome   Outcome
	Duration  time.Duration
}
