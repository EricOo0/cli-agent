package store

import (
	"context"
	"database/sql"
	"fmt"
	"time"

	"github.com/bytedance/cli-agent/internal/domain"
)

// EventRepo 负责可观测事件的持久化读写。
type EventRepo struct {
	db *sql.DB
}

// CreateEventParams 描述创建事件时需要写入的字段。
type CreateEventParams struct {
	SessionID string
	TurnID    string
	Type      string
	Summary   string
}

// NewEventRepo 创建事件仓储。
func NewEventRepo(db *sql.DB) *EventRepo {
	return &EventRepo{db: db}
}

// Create 新建一条事件记录。
func (r *EventRepo) Create(ctx context.Context, params CreateEventParams) (domain.Event, error) {
	event := domain.Event{
		ID:        newID("evt"),
		SessionID: params.SessionID,
		TurnID:    params.TurnID,
		Type:      params.Type,
		Summary:   params.Summary,
		CreatedAt: time.Now().UTC(),
	}

	_, err := r.db.ExecContext(
		ctx,
		`INSERT INTO events (id, session_id, turn_id, type, summary, created_at)
		 VALUES (?, ?, ?, ?, ?, ?)`,
		event.ID,
		event.SessionID,
		event.TurnID,
		event.Type,
		event.Summary,
		event.CreatedAt,
	)
	if err != nil {
		return domain.Event{}, fmt.Errorf("insert event: %w", err)
	}

	return event, nil
}

// ListRecentBySession 查询某个 session 最近的若干事件。
func (r *EventRepo) ListRecentBySession(ctx context.Context, sessionID string, limit int) ([]domain.Event, error) {
	rows, err := r.db.QueryContext(
		ctx,
		`SELECT id, session_id, turn_id, type, summary, created_at
		 FROM events
		 WHERE session_id = ?
		 ORDER BY created_at DESC
		 LIMIT ?`,
		sessionID,
		limit,
	)
	if err != nil {
		return nil, fmt.Errorf("query events: %w", err)
	}
	defer rows.Close()

	var events []domain.Event
	for rows.Next() {
		var event domain.Event
		if err := rows.Scan(
			&event.ID,
			&event.SessionID,
			&event.TurnID,
			&event.Type,
			&event.Summary,
			&event.CreatedAt,
		); err != nil {
			return nil, fmt.Errorf("scan event: %w", err)
		}
		events = append(events, event)
	}

	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate events: %w", err)
	}

	return events, nil
}
