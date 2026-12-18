package core

import "time"

type Outcome string

const (
	OutcomeOK        Outcome = "ok"
	OutcomeFailed    Outcome = "failed"
	OutcomeLimit     Outcome = "limit"
	OutcomeCancelled Outcome = "cancelled"
)

type Usage struct {
	InputTokens     int
	OutputTokens    int
	PremiumRequests int
	Windows         []PlanWindow
}

type PlanWindow struct {
	Provider string
	Name     string
	Used     float64
	ResetAt  time.Time
}

type UsageTotal struct {
	Provider        string
	Tasks           int
	InputTokens     int
	OutputTokens    int
	PremiumRequests int
}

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
	Attachments  []string
}

type MemoryKind string

const (
	MemorySummary    MemoryKind = "summary"
	MemoryDecision   MemoryKind = "decision"
	MemoryConvention MemoryKind = "convention"
	MemoryNote       MemoryKind = "note"
)

type Memory struct {
	ID        int64
	ProjectID int64
	CreatedAt time.Time
	Kind      MemoryKind
	Content   string
	EventID   int64
}

type UsageRecord struct {
	CreatedAt time.Time
	Provider  string
	Model     string
	Outcome   Outcome
	Duration  time.Duration
}
