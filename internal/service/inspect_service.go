package service

import (
	"context"
	"encoding/json"

	"github.com/bytedance/cli-agent/internal/domain"
	"github.com/bytedance/cli-agent/internal/store"
)

// InspectView 聚合 inspect/status 所需的主要运行时数据。
type InspectView struct {
	Session  domain.Session
	Tasks    []domain.Task
	Messages []domain.Message
	Events   []domain.Event
	Tools    []store.ToolCallView
	Shell    *ShellInspectSummary
}

type ShellInspectSummary struct {
	SourceTool     string `json:"source_tool"`
	Status         string `json:"status"`
	Exists         bool   `json:"exists"`
	SessionShellID string `json:"session_shell_id"`
	Cwd            string `json:"cwd"`
	CurrentCommand string `json:"current_command"`
	ElapsedMS      int64  `json:"elapsed_ms"`
	IdleMS         int64  `json:"idle_ms"`
	LastExitCode   string `json:"last_exit_code"`
	RecentOutput   string `json:"recent_output"`
	StatusMessage  string `json:"status_message"`
	CleanupStatus  string `json:"cleanup_status,omitempty"`
}

// InspectService 负责查询 session 的可观测数据视图。
type InspectService struct {
	sessions *store.SessionRepo
	tasks    *store.TaskRepo
	messages *store.MessageRepo
	events   *store.EventRepo
	tools    *store.ToolRepo
}

// NewInspectService 创建 inspect 查询服务。
func NewInspectService(sessions *store.SessionRepo, tasks *store.TaskRepo, messages *store.MessageRepo, events *store.EventRepo, tools *store.ToolRepo) *InspectService {
	return &InspectService{
		sessions: sessions,
		tasks:    tasks,
		messages: messages,
		events:   events,
		tools:    tools,
	}
}

// LoadSessionView 加载指定 session 的 inspect 视图。
func (s *InspectService) LoadSessionView(ctx context.Context, sessionID string, limit int) (InspectView, error) {
	session, err := s.sessions.Get(ctx, sessionID)
	if err != nil {
		return InspectView{}, err
	}

	tasks, err := s.tasks.ListBySession(ctx, sessionID)
	if err != nil {
		return InspectView{}, err
	}
	messages, err := s.messages.ListRecentBySession(ctx, sessionID, limit)
	if err != nil {
		return InspectView{}, err
	}
	events, err := s.events.ListRecentBySession(ctx, sessionID, limit)
	if err != nil {
		return InspectView{}, err
	}
	tools, err := s.tools.ListCallsBySession(ctx, sessionID, limit)
	if err != nil {
		return InspectView{}, err
	}

	return InspectView{
		Session:  session,
		Tasks:    tasks,
		Messages: messages,
		Events:   events,
		Tools:    tools,
		Shell:    buildShellInspectSummary(tools),
	}, nil
}

func buildShellInspectSummary(tools []store.ToolCallView) *ShellInspectSummary {
	for _, tool := range tools {
		if tool.ToolName != "shell" && tool.ToolName != "shell_status" && tool.ToolName != "shell_interrupt" && tool.ToolName != "shell_reset" {
			continue
		}
		if tool.OutputText == "" {
			continue
		}

		var snapshot ShellInspectSummary
		if err := json.Unmarshal([]byte(tool.OutputText), &snapshot); err != nil {
			continue
		}
		snapshot.SourceTool = tool.ToolName
		return &snapshot
	}
	return nil
}
