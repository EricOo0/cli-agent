package app

import (
	"context"
	"database/sql"
	"fmt"
	"os"
	"strings"

	"github.com/bytedance/cli-agent/internal/artifact"
	einoapp "github.com/bytedance/cli-agent/internal/eino"
	"github.com/bytedance/cli-agent/internal/observe"
	"github.com/bytedance/cli-agent/internal/runtime"
	"github.com/bytedance/cli-agent/internal/service"
	"github.com/bytedance/cli-agent/internal/shellsession"
	skillruntime "github.com/bytedance/cli-agent/internal/skills"
	"github.com/bytedance/cli-agent/internal/store"
	"github.com/bytedance/cli-agent/internal/tools"
)

type App struct {
	Config         Config
	Orchestrator   *runtime.Orchestrator
	SessionRepo    *store.SessionRepo
	InspectService *service.InspectService
	ExportService  *service.ExportService
	ShellManager   *shellsession.Manager
}

type localDeps struct {
	db            *sql.DB
	workspaceRoot string
	sessionRepo   *store.SessionRepo
	turnRepo      *store.TurnRepo
	messageRepo   *store.MessageRepo
	toolRepo      *store.ToolRepo
	taskRepo      *store.TaskRepo
	eventRepo     *store.EventRepo
	eventSink     *observe.EventSink
}

// BootstrapChatApp 构建 chat 命令所需的应用依赖。
//
// 入参:
//   - ctx: 启动阶段使用的上下文，用于数据库初始化和模型构建。
//   - cfg: 已完成环境变量加载的应用配置。
//
// 返回:
//   - *App: 包含运行时编排器的应用实例。
//   - error: 当配置校验、模型初始化或 SQLite 启动失败时返回错误。
func BootstrapChatApp(ctx context.Context, cfg Config, approval tools.ApprovalHandler) (*App, error) {
	if err := cfg.ValidateForChat(); err != nil {
		return nil, err
	}

	app, deps, err := bootstrapLocalApp(ctx, cfg)
	if err != nil {
		return nil, err
	}
	shellManager := shellsession.NewManager(deps.workspaceRoot, os.Environ())

	skillIndex := skillruntime.BuildIndex(deps.workspaceRoot, skillruntime.Scan(deps.workspaceRoot))
	systemPrompt := cfg.SystemPrompt
	if snippet := strings.TrimSpace(skillruntime.BuildPromptSnippet(skillIndex)); snippet != "" {
		if systemPrompt != "" {
			systemPrompt += "\n\n"
		}
		systemPrompt += snippet
	}

	modelCfg := einoapp.ModelConfig{
		Provider:     cfg.Provider,
		Model:        cfg.Model,
		APIKey:       cfg.APIKey,
		BaseURL:      cfg.BaseURL,
		SystemPrompt: systemPrompt,
		Timeout:      cfg.Timeout,
		MaxToolSteps: 25,
	}

	callbackBridge := einoapp.NewCallbackBridge(deps.toolRepo, deps.eventSink)
	readFileTool, err := tools.NewReadFileTool(deps.workspaceRoot)
	if err != nil {
		return nil, fmt.Errorf("build read_file tool: %w", err)
	}
	writeFileTool, err := tools.NewWriteFileTool(deps.workspaceRoot)
	if err != nil {
		return nil, fmt.Errorf("build write_file tool: %w", err)
	}
	shellTool, err := tools.NewShellTool(shellManager)
	if err != nil {
		return nil, fmt.Errorf("build shell tool: %w", err)
	}
	shellStatusTool, err := tools.NewShellStatusTool(shellManager)
	if err != nil {
		return nil, fmt.Errorf("build shell_status tool: %w", err)
	}
	shellInterruptTool, err := tools.NewShellInterruptTool(shellManager)
	if err != nil {
		return nil, fmt.Errorf("build shell_interrupt tool: %w", err)
	}
	shellResetTool, err := tools.NewShellResetTool(shellManager)
	if err != nil {
		return nil, fmt.Errorf("build shell_reset tool: %w", err)
	}
	editFileTool, err := tools.NewEditFileTool(deps.workspaceRoot)
	if err != nil {
		return nil, fmt.Errorf("build edit_file tool: %w", err)
	}
	todoWriteTool, err := tools.NewTodoWriteTool(deps.taskRepo)
	if err != nil {
		return nil, fmt.Errorf("build todo_write tool: %w", err)
	}
	skillsListTool, err := skillruntime.NewListTool(skillIndex)
	if err != nil {
		return nil, fmt.Errorf("build skills_list tool: %w", err)
	}
	skillsSearchTool, err := skillruntime.NewSearchTool(skillIndex)
	if err != nil {
		return nil, fmt.Errorf("build skills_search tool: %w", err)
	}
	skillLoadTool, err := skillruntime.NewLoadTool(skillIndex)
	if err != nil {
		return nil, fmt.Errorf("build skill_load tool: %w", err)
	}

	registry, err := tools.NewRegistry(callbackBridge, nil, approval, readFileTool, writeFileTool, editFileTool, shellTool, shellStatusTool, shellInterruptTool, shellResetTool, todoWriteTool, skillsListTool, skillsSearchTool, skillLoadTool)
	if err != nil {
		return nil, fmt.Errorf("build tool registry: %w", err)
	}

	agent, err := einoapp.NewAgent(ctx, modelCfg, registry)
	if err != nil {
		return nil, fmt.Errorf("bootstrap eino agent: %w", err)
	}

	app.Orchestrator = runtime.NewOrchestrator(
		deps.sessionRepo,
		deps.turnRepo,
		deps.messageRepo,
		deps.taskRepo,
		deps.toolRepo,
		deps.eventSink,
		einoapp.NewChatRunner(agent),
	)
	app.ShellManager = shellManager

	return app, nil
}

// BootstrapLocalApp 构建只依赖本地 SQLite 的应用依赖。
// 适用于 status / inspect / export 等不需要模型配置的命令。
func BootstrapLocalApp(ctx context.Context, cfg Config) (*App, error) {
	app, _, err := bootstrapLocalApp(ctx, cfg)
	return app, err
}

func bootstrapLocalApp(ctx context.Context, cfg Config) (*App, *localDeps, error) {
	workspaceRoot, err := os.Getwd()
	if err != nil {
		return nil, nil, fmt.Errorf("get working directory: %w", err)
	}

	db, err := store.OpenDB(ctx, cfg.DBPath)
	if err != nil {
		return nil, nil, fmt.Errorf("open sqlite db: %w", err)
	}

	deps := &localDeps{
		db:            db,
		workspaceRoot: workspaceRoot,
		sessionRepo:   store.NewSessionRepo(db),
		turnRepo:      store.NewTurnRepo(db),
		messageRepo:   store.NewMessageRepo(db),
		toolRepo:      store.NewToolRepo(db),
		taskRepo:      store.NewTaskRepo(db),
		eventRepo:     store.NewEventRepo(db),
	}
	deps.eventSink = observe.NewEventSink(deps.eventRepo)

	inspectService := service.NewInspectService(
		deps.sessionRepo,
		deps.taskRepo,
		deps.messageRepo,
		deps.eventRepo,
		deps.toolRepo,
	)
	exportService := service.NewExportService(
		inspectService,
		artifact.NewStore(".cli-agent/artifacts"),
	)

	app := &App{
		Config:         cfg,
		SessionRepo:    deps.sessionRepo,
		InspectService: inspectService,
		ExportService:  exportService,
	}

	return app, deps, nil
}
