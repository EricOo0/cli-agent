package domain

import "time"

const (
	TurnStatusRunning   = "running"
	TurnStatusCompleted = "completed"
	TurnStatusFailed    = "failed"
)

type Turn struct {
	ID              string
	SessionID       string
	TurnIndex       int
	Status          string
	UserInput       string
	AssistantOutput string
	CreatedAt       time.Time
	EndedAt         *time.Time
}
