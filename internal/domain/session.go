package domain

import "time"

const (
	SessionStatusActive = "active"
)

type Session struct {
	ID        string
	Title     string
	Goal      string
	Status    string
	CreatedAt time.Time
	UpdatedAt time.Time
}
