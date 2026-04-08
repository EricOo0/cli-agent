package runtime

import (
	"fmt"
	"strings"

	"github.com/bytedance/cli-agent/internal/domain"
)

type reminderBuilder struct{}

func newReminderBuilder() *reminderBuilder {
	return &reminderBuilder{}
}

func (b *reminderBuilder) Build(snapshot progressSnapshot, result stopPolicyResult) string {
	lines := []string{
		"系统提醒：当前还不能结束，请继续执行。",
		fmt.Sprintf("原因：%s。", result.Reason),
	}

	if len(snapshot.OpenTasks)+len(snapshot.RunningTasks) > 0 {
		lines = append(lines, "未完成任务如下：")
		for _, task := range append(append([]domain.Task{}, snapshot.RunningTasks...), snapshot.OpenTasks...) {
			lines = append(lines, fmt.Sprintf("- [%s] %s", task.Status, task.Title))
		}
	}

	if len(snapshot.RecentToolFailures) > 0 {
		lines = append(lines, "最近的工具失败：")
		for _, failure := range snapshot.RecentToolFailures {
			lines = append(lines, fmt.Sprintf("- %s: %s", failure.ToolName, failure.ErrorText))
		}
	}

	lines = append(lines, "请基于已有信息继续执行，不要直接宣称完成。")
	return strings.Join(lines, "\n")
}

func (b *reminderBuilder) BuildStalled(snapshot progressSnapshot, reason string) string {
	lines := []string{
		"当前流程已进入 stalled 状态，自动继续不会产生新的有效进展。",
		fmt.Sprintf("原因：%s。", reason),
	}

	if len(snapshot.OpenTasks)+len(snapshot.RunningTasks)+len(snapshot.BlockedTasks) > 0 {
		lines = append(lines, "当前未解决任务：")
		for _, task := range append(append([]domain.Task{}, snapshot.RunningTasks...), append(snapshot.OpenTasks, snapshot.BlockedTasks...)...) {
			lines = append(lines, fmt.Sprintf("- [%s] %s", task.Status, task.Title))
		}
	}

	if len(snapshot.RecentToolFailures) > 0 {
		lines = append(lines, "最近的工具失败：")
		for _, failure := range snapshot.RecentToolFailures {
			lines = append(lines, fmt.Sprintf("- %s: %s", failure.ToolName, failure.ErrorText))
		}
	}

	lines = append(lines, "请补充新的指令、信息或调整任务状态后再继续。")
	return strings.Join(lines, "\n")
}
