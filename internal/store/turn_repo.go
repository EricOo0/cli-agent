package store

import (
	"context"
	"database/sql"
	"fmt"
	"time"

	"github.com/bytedance/cli-agent/internal/domain"
)

type TurnRepo struct {
	db *sql.DB
}

// CreateTurnParams 描述创建 turn 时需要落库的字段。
type CreateTurnParams struct {
	SessionID string
	Status    string
	UserInput string
}

// NewTurnRepo 创建 turn 仓储。
func NewTurnRepo(db *sql.DB) *TurnRepo {
	return &TurnRepo{db: db}
}

// Create 新建一条 turn 记录。
//
// 入参:
//   - ctx: 数据库操作上下文。
//   - params: session 标识、初始状态和用户输入。
//
// 返回:
//   - domain.Turn: 已写入数据库的 turn 实体。
//   - error: 当 turn_index 计算或插入失败时返回错误。
func (r *TurnRepo) Create(ctx context.Context, params CreateTurnParams) (domain.Turn, error) {
	// turn_index 在单个 session 内单调递增，
	// 这样回放顺序稳定，不依赖 created_at 的时间精度。
	nextIndex, err := r.nextTurnIndex(ctx, params.SessionID)
	if err != nil {
		return domain.Turn{}, err
	}

	now := time.Now().UTC()
	turn := domain.Turn{
		ID:        newID("turn"),
		SessionID: params.SessionID,
		TurnIndex: nextIndex,
		Status:    params.Status,
		UserInput: params.UserInput,
		CreatedAt: now,
	}

	_, err = r.db.ExecContext(
		ctx,
		`INSERT INTO turns (id, session_id, turn_index, status, user_input, assistant_output, created_at, ended_at)
		 VALUES (?, ?, ?, ?, ?, ?, ?, ?)`,
		turn.ID,
		turn.SessionID,
		turn.TurnIndex,
		turn.Status,
		turn.UserInput,
		"",
		turn.CreatedAt,
		nil,
	)
	if err != nil {
		return domain.Turn{}, fmt.Errorf("insert turn: %w", err)
	}

	return turn, nil
}

// Complete 将 turn 标记为完成，并写入 assistant 输出。
//
// 入参:
//   - ctx: 数据库操作上下文。
//   - turnID: turn 唯一标识。
//   - assistantOutput: 模型生成的回复文本。
//
// 返回:
//   - domain.Turn: 更新后的 turn 实体。
//   - error: 当更新或回查失败时返回错误。
func (r *TurnRepo) Complete(ctx context.Context, turnID string, assistantOutput string) (domain.Turn, error) {
	endedAt := time.Now().UTC()
	if _, err := r.db.ExecContext(
		ctx,
		`UPDATE turns
		 SET status = ?, assistant_output = ?, ended_at = ?
		 WHERE id = ?`,
		domain.TurnStatusCompleted,
		assistantOutput,
		endedAt,
		turnID,
	); err != nil {
		return domain.Turn{}, fmt.Errorf("complete turn: %w", err)
	}

	return r.Get(ctx, turnID)
}

// Fail 将 turn 标记为失败，并记录错误信息。
//
// 入参:
//   - ctx: 数据库操作上下文。
//   - turnID: turn 唯一标识。
//   - assistantOutput: 失败原因或错误摘要。
//
// 返回:
//   - error: 当更新失败时返回错误。
func (r *TurnRepo) Fail(ctx context.Context, turnID string, assistantOutput string) error {
	endedAt := time.Now().UTC()
	if _, err := r.db.ExecContext(
		ctx,
		`UPDATE turns
		 SET status = ?, assistant_output = ?, ended_at = ?
		 WHERE id = ?`,
		domain.TurnStatusFailed,
		assistantOutput,
		endedAt,
		turnID,
	); err != nil {
		return fmt.Errorf("fail turn: %w", err)
	}

	return nil
}

// ListRecentBySession 查询某个 session 最近的若干 turns。
//
// 入参:
//   - ctx: 数据库操作上下文。
//   - sessionID: session 唯一标识。
//   - limit: 需要返回的最大 turn 数量。
//
// 返回:
//   - []domain.Turn: 按 turn_index 正序排列的 turn 列表。
//   - error: 当查询或扫描失败时返回错误。
func (r *TurnRepo) ListRecentBySession(ctx context.Context, sessionID string, limit int) ([]domain.Turn, error) {
	// 先按倒序截取最近 N 条，再按正序返回，
	// 这样调用方可以直接把结果按对话顺序回放给模型。
	rows, err := r.db.QueryContext(
		ctx,
		`SELECT id, session_id, turn_index, status, user_input, assistant_output, created_at, ended_at
		 FROM (
		     SELECT id, session_id, turn_index, status, user_input, assistant_output, created_at, ended_at
		     FROM turns
		     WHERE session_id = ?
		     ORDER BY turn_index DESC
		     LIMIT ?
		 )
		 ORDER BY turn_index ASC`,
		sessionID,
		limit,
	)
	if err != nil {
		return nil, fmt.Errorf("query recent turns: %w", err)
	}
	defer rows.Close()

	var turns []domain.Turn
	for rows.Next() {
		var turn domain.Turn
		if err := rows.Scan(
			&turn.ID,
			&turn.SessionID,
			&turn.TurnIndex,
			&turn.Status,
			&turn.UserInput,
			&turn.AssistantOutput,
			&turn.CreatedAt,
			&turn.EndedAt,
		); err != nil {
			return nil, fmt.Errorf("scan turn: %w", err)
		}
		turns = append(turns, turn)
	}

	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate turns: %w", err)
	}

	return turns, nil
}

// Get 按 turn id 查询单条 turn。
//
// 入参:
//   - ctx: 数据库操作上下文。
//   - turnID: turn 唯一标识。
//
// 返回:
//   - domain.Turn: 命中的 turn 实体。
//   - error: 当查询失败时返回错误。
func (r *TurnRepo) Get(ctx context.Context, turnID string) (domain.Turn, error) {
	var turn domain.Turn

	err := r.db.QueryRowContext(
		ctx,
		`SELECT id, session_id, turn_index, status, user_input, assistant_output, created_at, ended_at
		 FROM turns
		 WHERE id = ?`,
		turnID,
	).Scan(
		&turn.ID,
		&turn.SessionID,
		&turn.TurnIndex,
		&turn.Status,
		&turn.UserInput,
		&turn.AssistantOutput,
		&turn.CreatedAt,
		&turn.EndedAt,
	)
	if err != nil {
		return domain.Turn{}, fmt.Errorf("query turn: %w", err)
	}

	return turn, nil
}

// nextTurnIndex 计算指定 session 的下一个 turn_index。
func (r *TurnRepo) nextTurnIndex(ctx context.Context, sessionID string) (int, error) {
	var nextIndex int
	if err := r.db.QueryRowContext(
		ctx,
		`SELECT COALESCE(MAX(turn_index), 0) + 1 FROM turns WHERE session_id = ?`,
		sessionID,
	).Scan(&nextIndex); err != nil {
		return 0, fmt.Errorf("query next turn index: %w", err)
	}

	return nextIndex, nil
}
