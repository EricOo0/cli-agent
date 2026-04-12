package store

import (
	"context"
	"database/sql"
	"fmt"
	"time"

	"github.com/bytedance/cli-agent/internal/domain"
)

// ToolRepo 负责工具调用及结果的持久化读写。
type ToolRepo struct {
	db *sql.DB
}

// ToolFailure 描述一次最近的工具失败摘要。
type ToolFailure struct {
	ToolName  string
	ErrorText string
}

// ToolCallView 描述 inspect 输出所需的工具调用视图。
type ToolCallView struct {
	ToolName   string
	Status     string
	InputJSON  string
	OutputText string
	ErrorText  string
}

// CreateToolCallParams 描述工具调用开始时需要写入的字段。
type CreateToolCallParams struct {
	SessionID string
	TurnID    string
	ToolName  string
	InputJSON string
	Status    string
}

// CreateToolResultParams 描述工具调用结果需要写入的字段。
type CreateToolResultParams struct {
	SessionID    string
	TurnID       string
	ToolName     string
	ToolCallID   string
	Status       string
	OutputText   string
	ArtifactPath string
	ErrorText    string
}

// NewToolRepo 创建工具记录仓储。
func NewToolRepo(db *sql.DB) *ToolRepo {
	return &ToolRepo{db: db}
}

// CreateCall 新建一条工具调用记录。
func (r *ToolRepo) CreateCall(ctx context.Context, params CreateToolCallParams) (domain.ToolCall, error) {
	call := domain.ToolCall{
		ID:        newID("toolcall"),
		SessionID: params.SessionID,
		TurnID:    params.TurnID,
		ToolName:  params.ToolName,
		InputJSON: params.InputJSON,
		Status:    params.Status,
		StartedAt: time.Now().UTC(),
	}

	_, err := r.db.ExecContext(
		ctx,
		`INSERT INTO tool_calls (id, session_id, turn_id, tool_name, input_json, status, started_at, completed_at)
		 VALUES (?, ?, ?, ?, ?, ?, ?, ?)`,
		call.ID,
		call.SessionID,
		call.TurnID,
		call.ToolName,
		call.InputJSON,
		call.Status,
		call.StartedAt,
		nil,
	)
	if err != nil {
		return domain.ToolCall{}, fmt.Errorf("insert tool call: %w", err)
	}

	return call, nil
}

// CompleteCall 更新工具调用状态和完成时间。
func (r *ToolRepo) CompleteCall(ctx context.Context, callID string, status string) error {
	completedAt := time.Now().UTC()
	if _, err := r.db.ExecContext(
		ctx,
		`UPDATE tool_calls SET status = ?, completed_at = ? WHERE id = ?`,
		status,
		completedAt,
		callID,
	); err != nil {
		return fmt.Errorf("complete tool call: %w", err)
	}

	return nil
}

// CreateResult 新建一条工具结果记录。
func (r *ToolRepo) CreateResult(ctx context.Context, params CreateToolResultParams) (domain.ToolResult, error) {
	result := domain.ToolResult{
		ID:           newID("toolresult"),
		ToolCallID:   params.ToolCallID,
		Status:       params.Status,
		OutputText:   params.OutputText,
		ArtifactPath: params.ArtifactPath,
		ErrorText:    params.ErrorText,
		CreatedAt:    time.Now().UTC(),
	}

	_, err := r.db.ExecContext(
		ctx,
		`INSERT INTO tool_results (id, tool_call_id, status, output_text, artifact_path, error_text, created_at)
		 VALUES (?, ?, ?, ?, ?, ?, ?)`,
		result.ID,
		result.ToolCallID,
		result.Status,
		result.OutputText,
		result.ArtifactPath,
		result.ErrorText,
		result.CreatedAt,
	)
	if err != nil {
		return domain.ToolResult{}, fmt.Errorf("insert tool result: %w", err)
	}

	return result, nil
}

// ListRecentFailuresBySession 查询某个 session 最近的工具失败记录。
func (r *ToolRepo) ListRecentFailuresBySession(ctx context.Context, sessionID string, limit int) ([]ToolFailure, error) {
	rows, err := r.db.QueryContext(
		ctx,
		`SELECT tc.tool_name, tr.error_text
		 FROM tool_results tr
		 JOIN tool_calls tc ON tc.id = tr.tool_call_id
		 WHERE tc.session_id = ? AND tr.status = ?
		 ORDER BY tr.created_at DESC
		 LIMIT ?`,
		sessionID,
		domain.ToolCallStatusFailed,
		limit,
	)
	if err != nil {
		return nil, fmt.Errorf("query recent tool failures: %w", err)
	}
	defer rows.Close()

	var failures []ToolFailure
	for rows.Next() {
		var failure ToolFailure
		if err := rows.Scan(&failure.ToolName, &failure.ErrorText); err != nil {
			return nil, fmt.Errorf("scan tool failure: %w", err)
		}
		failures = append(failures, failure)
	}

	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate tool failures: %w", err)
	}

	return failures, nil
}

// ListCallsBySession 查询某个 session 最近的工具调用视图。
func (r *ToolRepo) ListCallsBySession(ctx context.Context, sessionID string, limit int) ([]ToolCallView, error) {
	rows, err := r.db.QueryContext(
		ctx,
		`SELECT tc.tool_name, tc.status, tc.input_json, COALESCE(tr.output_text, ''), COALESCE(tr.error_text, '')
		 FROM tool_calls tc
		 LEFT JOIN tool_results tr ON tr.tool_call_id = tc.id
		 WHERE tc.session_id = ?
		 ORDER BY tc.started_at DESC
		 LIMIT ?`,
		sessionID,
		limit,
	)
	if err != nil {
		return nil, fmt.Errorf("query tool calls: %w", err)
	}
	defer rows.Close()

	var calls []ToolCallView
	for rows.Next() {
		var call ToolCallView
		if err := rows.Scan(&call.ToolName, &call.Status, &call.InputJSON, &call.OutputText, &call.ErrorText); err != nil {
			return nil, fmt.Errorf("scan tool call: %w", err)
		}
		calls = append(calls, call)
	}

	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate tool calls: %w", err)
	}

	return calls, nil
}
