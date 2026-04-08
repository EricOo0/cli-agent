package store

import (
	"context"
	"database/sql"
	"fmt"
	"time"

	"github.com/bytedance/cli-agent/internal/domain"
)

// MessageRepo 负责 transcript message 的持久化读写。
type MessageRepo struct {
	db *sql.DB
}

// CreateMessageParams 描述创建 message 时需要落库的字段。
type CreateMessageParams struct {
	SessionID string
	TurnID    string
	Role      string
	Content   string
}

// NewMessageRepo 创建 message 仓储。
func NewMessageRepo(db *sql.DB) *MessageRepo {
	return &MessageRepo{db: db}
}

// Create 新建一条 message 记录。
func (r *MessageRepo) Create(ctx context.Context, params CreateMessageParams) (domain.Message, error) {
	message := domain.Message{
		ID:        newID("msg"),
		SessionID: params.SessionID,
		TurnID:    params.TurnID,
		Role:      params.Role,
		Content:   params.Content,
		CreatedAt: time.Now().UTC(),
	}

	_, err := r.db.ExecContext(
		ctx,
		`INSERT INTO messages (id, session_id, turn_id, role, content, created_at)
		 VALUES (?, ?, ?, ?, ?, ?)`,
		message.ID,
		message.SessionID,
		message.TurnID,
		message.Role,
		message.Content,
		message.CreatedAt,
	)
	if err != nil {
		return domain.Message{}, fmt.Errorf("insert message: %w", err)
	}

	return message, nil
}

// ListRecentBySession 查询某个 session 最近的若干 messages。
func (r *MessageRepo) ListRecentBySession(ctx context.Context, sessionID string, limit int) ([]domain.Message, error) {
	rows, err := r.db.QueryContext(
		ctx,
		`SELECT id, session_id, turn_id, role, content, created_at
		 FROM (
		     SELECT id, session_id, turn_id, role, content, created_at
		     FROM messages
		     WHERE session_id = ?
		     ORDER BY created_at DESC
		     LIMIT ?
		 )
		 ORDER BY created_at ASC`,
		sessionID,
		limit,
	)
	if err != nil {
		return nil, fmt.Errorf("query recent messages: %w", err)
	}
	defer rows.Close()

	var messages []domain.Message
	for rows.Next() {
		var message domain.Message
		if err := rows.Scan(
			&message.ID,
			&message.SessionID,
			&message.TurnID,
			&message.Role,
			&message.Content,
			&message.CreatedAt,
		); err != nil {
			return nil, fmt.Errorf("scan message: %w", err)
		}
		messages = append(messages, message)
	}

	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate messages: %w", err)
	}

	return messages, nil
}
