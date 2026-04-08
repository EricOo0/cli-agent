package runtime

import (
	"context"
	"fmt"
	"strings"

	"github.com/bytedance/cli-agent/internal/domain"
	"github.com/bytedance/cli-agent/internal/store"
)

type progressTracker struct {
	tasks *store.TaskRepo
	tools *store.ToolRepo
}

type progressSnapshot struct {
	Tasks                     []domain.Task
	OpenTasks                 []domain.Task
	RunningTasks              []domain.Task
	BlockedTasks              []domain.Task
	DoneTasks                 []domain.Task
	RecentToolFailures        []store.ToolFailure
	HasVerificationEvidence   bool
	AssistantClaimsCompletion bool
	AssistantAsksUser         bool
	ProgressSignature         string
}

func newProgressTracker(tasks *store.TaskRepo, tools *store.ToolRepo) *progressTracker {
	return &progressTracker{
		tasks: tasks,
		tools: tools,
	}
}

func (t *progressTracker) Snapshot(ctx context.Context, sessionID string, assistantReply string) (progressSnapshot, error) {
	tasks, err := t.tasks.ListBySession(ctx, sessionID)
	if err != nil {
		return progressSnapshot{}, err
	}

	failures, err := t.tools.ListRecentFailuresBySession(ctx, sessionID, 5)
	if err != nil {
		return progressSnapshot{}, err
	}

	snapshot := progressSnapshot{
		Tasks:                     tasks,
		RecentToolFailures:        failures,
		HasVerificationEvidence:   hasVerificationEvidence(tasks, failures),
		AssistantClaimsCompletion: assistantClaimsCompletion(assistantReply),
		AssistantAsksUser:         assistantAsksUser(assistantReply),
	}

	for _, task := range tasks {
		switch task.Status {
		case domain.TaskStatusOpen:
			snapshot.OpenTasks = append(snapshot.OpenTasks, task)
		case domain.TaskStatusRunning:
			snapshot.RunningTasks = append(snapshot.RunningTasks, task)
		case domain.TaskStatusBlocked:
			snapshot.BlockedTasks = append(snapshot.BlockedTasks, task)
		case domain.TaskStatusDone:
			snapshot.DoneTasks = append(snapshot.DoneTasks, task)
		}
	}
	snapshot.ProgressSignature = buildProgressSignature(snapshot)

	return snapshot, nil
}

func buildProgressSignature(snapshot progressSnapshot) string {
	parts := make([]string, 0, len(snapshot.Tasks)+len(snapshot.RecentToolFailures)+4)

	for _, task := range snapshot.Tasks {
		parts = append(parts, fmt.Sprintf("task:%d:%s:%s", task.Position, task.Title, task.Status))
	}

	for _, failure := range snapshot.RecentToolFailures {
		parts = append(parts, fmt.Sprintf("failure:%s:%s", failure.ToolName, failure.ErrorText))
	}

	parts = append(parts, fmt.Sprintf("asks_user:%t", snapshot.AssistantAsksUser))
	parts = append(parts, fmt.Sprintf("claims_completion:%t", snapshot.AssistantClaimsCompletion))

	return strings.Join(parts, "|")
}

func hasVerificationEvidence(tasks []domain.Task, failures []store.ToolFailure) bool {
	if len(failures) > 0 {
		return true
	}

	for _, task := range tasks {
		if task.Status == domain.TaskStatusDone {
			return true
		}
	}

	return false
}

func assistantClaimsCompletion(reply string) bool {
	reply = strings.ToLower(strings.TrimSpace(reply))
	if reply == "" {
		return false
	}

	keywords := []string{
		"已完成", "完成了", "已经完成", "done", "completed", "finished", "all set",
	}
	for _, keyword := range keywords {
		if strings.Contains(reply, strings.ToLower(keyword)) {
			return true
		}
	}

	return false
}

func assistantAsksUser(reply string) bool {
	reply = strings.TrimSpace(reply)
	if reply == "" {
		return false
	}

	keywords := []string{"请提供", "请确认", "需要你", "能否", "可以提供", "？", "?"}
	for _, keyword := range keywords {
		if strings.Contains(reply, keyword) {
			return true
		}
	}

	return false
}
