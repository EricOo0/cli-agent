package store

import (
	"context"
	"database/sql"
	"fmt"
	"time"

	"github.com/bytedance/cli-agent/internal/domain"
)

// TaskRepo 负责 session 任务列表的持久化读写。
type TaskRepo struct {
	db *sql.DB
}

// TaskRecord 描述单条任务写入内容。
type TaskRecord struct {
	Title    string
	Status   string
	Position int
}

// NewTaskRepo 创建任务仓储。
func NewTaskRepo(db *sql.DB) *TaskRepo {
	return &TaskRepo{db: db}
}

// ReplaceForSession 使用给定任务列表覆盖某个 session 的全部任务。
func (r *TaskRepo) ReplaceForSession(ctx context.Context, sessionID string, tasks []TaskRecord) ([]domain.Task, error) {
	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return nil, fmt.Errorf("begin task transaction: %w", err)
	}
	defer func() {
		_ = tx.Rollback()
	}()

	if _, err := tx.ExecContext(ctx, `DELETE FROM tasks WHERE session_id = ?`, sessionID); err != nil {
		return nil, fmt.Errorf("delete existing tasks: %w", err)
	}

	now := time.Now().UTC()
	result := make([]domain.Task, 0, len(tasks))
	for index, task := range tasks {
		record := domain.Task{
			ID:        newID("task"),
			SessionID: sessionID,
			Title:     task.Title,
			Status:    task.Status,
			Position:  index + 1,
			CreatedAt: now,
			UpdatedAt: now,
		}

		if task.Position > 0 {
			record.Position = task.Position
		}

		if _, err := tx.ExecContext(
			ctx,
			`INSERT INTO tasks (id, session_id, title, status, position, created_at, updated_at)
			 VALUES (?, ?, ?, ?, ?, ?, ?)`,
			record.ID,
			record.SessionID,
			record.Title,
			record.Status,
			record.Position,
			record.CreatedAt,
			record.UpdatedAt,
		); err != nil {
			return nil, fmt.Errorf("insert task: %w", err)
		}

		result = append(result, record)
	}

	if err := tx.Commit(); err != nil {
		return nil, fmt.Errorf("commit task transaction: %w", err)
	}

	return result, nil
}

// ListBySession 查询某个 session 的任务列表。
func (r *TaskRepo) ListBySession(ctx context.Context, sessionID string) ([]domain.Task, error) {
	rows, err := r.db.QueryContext(
		ctx,
		`SELECT id, session_id, title, status, position, created_at, updated_at
		 FROM tasks
		 WHERE session_id = ?
		 ORDER BY position ASC, created_at ASC`,
		sessionID,
	)
	if err != nil {
		return nil, fmt.Errorf("query tasks: %w", err)
	}
	defer rows.Close()

	var tasks []domain.Task
	for rows.Next() {
		var task domain.Task
		if err := rows.Scan(
			&task.ID,
			&task.SessionID,
			&task.Title,
			&task.Status,
			&task.Position,
			&task.CreatedAt,
			&task.UpdatedAt,
		); err != nil {
			return nil, fmt.Errorf("scan task: %w", err)
		}
		tasks = append(tasks, task)
	}

	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate tasks: %w", err)
	}

	return tasks, nil
}
