package store

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"time"

	"github.com/bytedance/cli-agent/internal/domain"
)

type SessionRepo struct {
	db *sql.DB
}

// CreateSessionParams 描述创建 session 时需要写入的业务字段。
type CreateSessionParams struct {
	Title string
	Goal  string
}

// NewSessionRepo 创建 session 仓储。
func NewSessionRepo(db *sql.DB) *SessionRepo {
	return &SessionRepo{db: db}
}

// Create 新建一条 session 记录。
//
// 入参:
//   - ctx: 数据库操作上下文。
//   - params: session 标题和目标信息。
//
// 返回:
//   - domain.Session: 已写入数据库的 session 实体。
//   - error: 当插入失败时返回错误。
func (r *SessionRepo) Create(ctx context.Context, params CreateSessionParams) (domain.Session, error) {
	now := time.Now().UTC()
	session := domain.Session{
		ID:        newID("sess"),
		Title:     params.Title,
		Goal:      params.Goal,
		Status:    domain.SessionStatusActive,
		CreatedAt: now,
		UpdatedAt: now,
	}

	_, err := r.db.ExecContext(
		ctx,
		`INSERT INTO sessions (id, title, goal, status, created_at, updated_at)
		 VALUES (?, ?, ?, ?, ?, ?)`,
		session.ID,
		session.Title,
		session.Goal,
		session.Status,
		session.CreatedAt,
		session.UpdatedAt,
	)
	if err != nil {
		return domain.Session{}, fmt.Errorf("insert session: %w", err)
	}

	return session, nil
}

// Get 按 session id 查询单条 session。
//
// 入参:
//   - ctx: 数据库操作上下文。
//   - id: session 唯一标识。
//
// 返回:
//   - domain.Session: 命中的 session 实体。
//   - error: 当 session 不存在或查询失败时返回错误。
func (r *SessionRepo) Get(ctx context.Context, id string) (domain.Session, error) {
	var session domain.Session

	err := r.db.QueryRowContext(
		ctx,
		`SELECT id, title, goal, status, created_at, updated_at
		 FROM sessions
		 WHERE id = ?`,
		id,
	).Scan(
		&session.ID,
		&session.Title,
		&session.Goal,
		&session.Status,
		&session.CreatedAt,
		&session.UpdatedAt,
	)
	if errors.Is(err, sql.ErrNoRows) {
		return domain.Session{}, fmt.Errorf("session %s not found", id)
	}
	if err != nil {
		return domain.Session{}, fmt.Errorf("query session: %w", err)
	}

	return session, nil
}

// Touch 更新 session 的最近活跃时间。
//
// 入参:
//   - ctx: 数据库操作上下文。
//   - id: session 唯一标识。
//   - updatedAt: 需要写入的最新活跃时间。
//
// 返回:
//   - error: 当 session 不存在或更新失败时返回错误。
func (r *SessionRepo) Touch(ctx context.Context, id string, updatedAt time.Time) error {
	// Touch 单独保留出来，是为了后续即使不是 chat turn 触发，
	// 也可以更新 session 的最近活跃时间。
	result, err := r.db.ExecContext(
		ctx,
		`UPDATE sessions SET updated_at = ? WHERE id = ?`,
		updatedAt,
		id,
	)
	if err != nil {
		return fmt.Errorf("touch session: %w", err)
	}

	rows, err := result.RowsAffected()
	if err != nil {
		return fmt.Errorf("touch session rows affected: %w", err)
	}
	if rows == 0 {
		return fmt.Errorf("session %s not found", id)
	}

	return nil
}

// GetLatest 查询最近更新的一条 session。
func (r *SessionRepo) GetLatest(ctx context.Context) (domain.Session, error) {
	var session domain.Session

	err := r.db.QueryRowContext(
		ctx,
		`SELECT id, title, goal, status, created_at, updated_at
		 FROM sessions
		 ORDER BY updated_at DESC
		 LIMIT 1`,
	).Scan(
		&session.ID,
		&session.Title,
		&session.Goal,
		&session.Status,
		&session.CreatedAt,
		&session.UpdatedAt,
	)
	if errors.Is(err, sql.ErrNoRows) {
		return domain.Session{}, fmt.Errorf("no session found")
	}
	if err != nil {
		return domain.Session{}, fmt.Errorf("query latest session: %w", err)
	}

	return session, nil
}
