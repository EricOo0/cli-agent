package tools

import (
	"context"
	"fmt"
	"strings"

	"github.com/bytedance/cli-agent/internal/domain"
	"github.com/bytedance/cli-agent/internal/store"
	einotool "github.com/cloudwego/eino/components/tool"
	"github.com/cloudwego/eino/components/tool/utils"
)

type todoItemInput struct {
	Title    string `json:"title" jsonschema:"description=任务标题"`
	Status   string `json:"status" jsonschema:"description=open,running,blocked,done 之一"`
	Position int    `json:"position,omitempty" jsonschema:"description=任务顺序，从 1 开始"`
}

type todoWriteInput struct {
	Items []todoItemInput `json:"items" jsonschema:"description=完整任务列表，调用时将覆盖当前 session 的已有任务"`
}

type todoWriteOutput struct {
	OK           bool     `json:"ok"`
	SessionID    string   `json:"session_id"`
	TaskCount    int      `json:"task_count"`
	Titles       []string `json:"titles"`
	ArtifactPath string   `json:"artifact_path"`
}

// NewTodoWriteTool 创建任务覆盖写入工具。
func NewTodoWriteTool(taskRepo *store.TaskRepo) (einotool.InvokableTool, error) {
	return utils.InferTool("todo_write", "覆盖写入当前 session 的任务列表。", func(ctx context.Context, input todoWriteInput) (todoWriteOutput, error) {
		execCtx, ok := ExecutionContextFromContext(ctx)
		if !ok || execCtx.SessionID == "" {
			return todoWriteOutput{}, fmt.Errorf("missing session context for todo_write")
		}

		records := make([]store.TaskRecord, 0, len(input.Items))
		titles := make([]string, 0, len(input.Items))
		for index, item := range input.Items {
			title := strings.TrimSpace(item.Title)
			if title == "" {
				return todoWriteOutput{}, fmt.Errorf("todo item %d has empty title", index)
			}
			status := normalizeTaskStatus(item.Status)
			if status == "" {
				return todoWriteOutput{}, fmt.Errorf("todo item %q has invalid status %q", title, item.Status)
			}
			records = append(records, store.TaskRecord{
				Title:    title,
				Status:   status,
				Position: item.Position,
			})
			titles = append(titles, title)
		}

		if _, err := taskRepo.ReplaceForSession(ctx, execCtx.SessionID, records); err != nil {
			return todoWriteOutput{}, fmt.Errorf("replace tasks: %w", err)
		}

		return todoWriteOutput{
			OK:           true,
			SessionID:    execCtx.SessionID,
			TaskCount:    len(records),
			Titles:       titles,
			ArtifactPath: "",
		}, nil
	})
}

func normalizeTaskStatus(status string) string {
	switch strings.TrimSpace(strings.ToLower(status)) {
	case domain.TaskStatusOpen:
		return domain.TaskStatusOpen
	case domain.TaskStatusRunning:
		return domain.TaskStatusRunning
	case domain.TaskStatusBlocked:
		return domain.TaskStatusBlocked
	case domain.TaskStatusDone:
		return domain.TaskStatusDone
	default:
		return ""
	}
}
