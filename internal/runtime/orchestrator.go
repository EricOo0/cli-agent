package runtime

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/bytedance/cli-agent/internal/domain"
	"github.com/bytedance/cli-agent/internal/observe"
	"github.com/bytedance/cli-agent/internal/store"
	"github.com/bytedance/cli-agent/internal/tools"
)

type ChatExecutor interface {
	Reply(ctx context.Context, history []ChatMessage, sessionID string, turnID string, input string) (string, error)
}

// Orchestrator 是 Phase 2 的运行时编排入口。
// 它负责串联 session/turn 持久化与模型调用，不让 CLI 直接依赖底层执行细节。
type Orchestrator struct {
	sessions *store.SessionRepo
	turns    *store.TurnRepo
	messages *store.MessageRepo
	tasks    *store.TaskRepo
	tools    *store.ToolRepo
	events   *observe.EventSink
	chat     ChatExecutor
	tracker  *progressTracker
	policy   *stopPolicy
	reminder *reminderBuilder
}

// NewOrchestrator 创建运行时编排器。
//
// 入参:
//   - sessions: session 持久化仓储。
//   - turns: turn 持久化仓储。
//   - messages: message 持久化仓储。
//   - tasks: task 持久化仓储。
//   - tools: tool 持久化仓储。
//   - chat: 底层聊天执行器，通常由 Eino 适配器实现。
//
// 返回:
//   - *Orchestrator: 可供 CLI 调用的运行时入口。
func NewOrchestrator(sessions *store.SessionRepo, turns *store.TurnRepo, messages *store.MessageRepo, tasks *store.TaskRepo, toolsRepo *store.ToolRepo, events *observe.EventSink, chat ChatExecutor) *Orchestrator {
	return &Orchestrator{
		sessions: sessions,
		turns:    turns,
		messages: messages,
		tasks:    tasks,
		tools:    toolsRepo,
		events:   events,
		chat:     chat,
		tracker:  newProgressTracker(tasks, toolsRepo),
		policy:   newStopPolicy(),
		reminder: newReminderBuilder(),
	}
}

// RunTurn 执行一次完整的聊天回合。
//
// 主要流程:
//  1. 校验并规范化用户输入。
//  2. 创建或加载 session。
//  3. 读取最近 messages 作为历史上下文。
//  4. 先落一条 running turn，再写入 user message。
//  5. 调用模型并写入 assistant message。
//  6. 将模型结果回写为 completed / failed，并刷新 session 活跃时间。
//
// 入参:
//   - ctx: 本次回合的执行上下文。
//   - req: 包含 session 标识和用户输入的请求体。
//
// 返回:
//   - ChatTurnResult: 包含 session id、turn id、turn index 和 assistant 输出。
//   - error: 当 session/turn 持久化或模型调用失败时返回错误。
func (o *Orchestrator) RunTurn(ctx context.Context, req ChatTurnRequest) (ChatTurnResult, error) {
	userInput := req.NormalizedInput()
	if userInput == "" {
		return ChatTurnResult{}, fmt.Errorf("user input cannot be empty")
	}

	sessionID := req.SessionID
	if sessionID == "" {
		// 首轮对话先创建持久化 session，这样后续增加 resume / inspect 能力时，
		// 不需要再次调整 CLI 的输入输出约定。
		session, err := o.sessions.Create(ctx, store.CreateSessionParams{
			Title: sessionTitleFromInput(userInput),
			Goal:  userInput,
		})
		if err != nil {
			return ChatTurnResult{}, fmt.Errorf("create session: %w", err)
		}
		sessionID = session.ID
	} else {
		if _, err := o.sessions.Get(ctx, sessionID); err != nil {
			return ChatTurnResult{}, fmt.Errorf("load session %s: %w", sessionID, err)
		}
	}

	priorMessages, err := o.messages.ListRecentBySession(ctx, sessionID, 40)
	if err != nil {
		return ChatTurnResult{}, fmt.Errorf("list recent messages: %w", err)
	}
	currentMessages := append([]domain.Message{}, priorMessages...)

	// 在调模型前先落一条 running turn，这样即使模型调用失败，
	// 本地状态里也能看到这次执行痕迹。
	turn, err := o.turns.Create(ctx, store.CreateTurnParams{
		SessionID: sessionID,
		Status:    domain.TurnStatusRunning,
		UserInput: userInput,
	})
	if err != nil {
		return ChatTurnResult{}, fmt.Errorf("create turn: %w", err)
	}
	o.events.Record(ctx, store.CreateEventParams{
		SessionID: sessionID,
		TurnID:    turn.ID,
		Type:      domain.EventTypeTurnStarted,
		Summary:   userInput,
	})

	if _, err := o.messages.Create(ctx, store.CreateMessageParams{
		SessionID: sessionID,
		TurnID:    turn.ID,
		Role:      domain.MessageRoleUser,
		Content:   userInput,
	}); err != nil {
		return ChatTurnResult{}, fmt.Errorf("create user message: %w", err)
	}
	currentMessages = append(currentMessages, domain.Message{
		SessionID: sessionID,
		TurnID:    turn.ID,
		Role:      domain.MessageRoleUser,
		Content:   userInput,
	})

	ctx = tools.WithTranscriptEventHandler(ctx, func(event tools.TranscriptEvent) {
		if strings.TrimSpace(event.Content) == "" {
			return
		}
		role := event.Role
		if role == "" {
			role = domain.MessageRoleAssistant
		}
		if _, err := o.messages.Create(ctx, store.CreateMessageParams{
			SessionID: sessionID,
			TurnID:    turn.ID,
			Role:      role,
			Content:   event.Content,
		}); err == nil {
			currentMessages = append(currentMessages, domain.Message{
				SessionID: sessionID,
				TurnID:    turn.ID,
				Role:      role,
				Content:   event.Content,
			})
		}
	})

	o.events.Record(ctx, store.CreateEventParams{
		SessionID: sessionID,
		TurnID:    turn.ID,
		Type:      domain.EventTypeModelRequested,
		Summary:   "initial request",
	})
	reply, replyErr := o.chat.Reply(ctx, buildHistory(priorMessages), sessionID, turn.ID, userInput)
	if replyErr != nil {
		if failErr := o.turns.Fail(ctx, turn.ID, replyErr.Error()); failErr != nil {
			return ChatTurnResult{}, fmt.Errorf("model reply failed: %v; additionally failed to mark turn failed: %w", replyErr, failErr)
		}
		_ = o.sessions.Touch(ctx, sessionID, time.Now().UTC())
		return ChatTurnResult{}, fmt.Errorf("generate assistant reply: %w", replyErr)
	}
	o.events.Record(ctx, store.CreateEventParams{
		SessionID: sessionID,
		TurnID:    turn.ID,
		Type:      domain.EventTypeModelCompleted,
		Summary:   "initial response",
	})

	if _, err := o.messages.Create(ctx, store.CreateMessageParams{
		SessionID: sessionID,
		TurnID:    turn.ID,
		Role:      domain.MessageRoleAssistant,
		Content:   reply,
	}); err != nil {
		return ChatTurnResult{}, fmt.Errorf("create assistant message: %w", err)
	}
	currentMessages = append(currentMessages, domain.Message{
		SessionID: sessionID,
		TurnID:    turn.ID,
		Role:      domain.MessageRoleAssistant,
		Content:   reply,
	})

	const maxContinueLoops = 2
	finalReply := reply
	lastContinueSignature := ""
	for loop := 0; loop < maxContinueLoops; loop++ {
		snapshot, err := o.tracker.Snapshot(ctx, sessionID, finalReply)
		if err != nil {
			return ChatTurnResult{}, fmt.Errorf("build progress snapshot: %w", err)
		}

		decision := o.policy.Evaluate(snapshot)
		if decision.Decision != stopDecisionContinue {
			break
		}
		if snapshot.ProgressSignature != "" && snapshot.ProgressSignature == lastContinueSignature {
			finalReply = o.reminder.BuildStalled(snapshot, "连续两轮 stop-policy 判断都没有观察到新的有效进展")
			break
		}
		lastContinueSignature = snapshot.ProgressSignature

		reminder := o.reminder.Build(snapshot, decision)
		o.events.Record(ctx, store.CreateEventParams{
			SessionID: sessionID,
			TurnID:    turn.ID,
			Type:      domain.EventTypeModelRequested,
			Summary:   "stop-policy reminder",
		})
		finalReply, err = o.chat.Reply(ctx, buildHistory(currentMessages), sessionID, turn.ID, reminder)
		if err != nil {
			return ChatTurnResult{}, fmt.Errorf("continue after stop-policy reminder: %w", err)
		}
		o.events.Record(ctx, store.CreateEventParams{
			SessionID: sessionID,
			TurnID:    turn.ID,
			Type:      domain.EventTypeModelCompleted,
			Summary:   "stop-policy follow-up",
		})
		currentMessages = append(currentMessages, domain.Message{
			SessionID: sessionID,
			TurnID:    turn.ID,
			Role:      domain.MessageRoleUser,
			Content:   reminder,
		})
		if _, err := o.messages.Create(ctx, store.CreateMessageParams{
			SessionID: sessionID,
			TurnID:    turn.ID,
			Role:      domain.MessageRoleAssistant,
			Content:   finalReply,
		}); err != nil {
			return ChatTurnResult{}, fmt.Errorf("create follow-up assistant message: %w", err)
		}
		currentMessages = append(currentMessages, domain.Message{
			SessionID: sessionID,
			TurnID:    turn.ID,
			Role:      domain.MessageRoleAssistant,
			Content:   finalReply,
		})
	}

	completedTurn, err := o.turns.Complete(ctx, turn.ID, finalReply)
	if err != nil {
		return ChatTurnResult{}, fmt.Errorf("complete turn after stop-policy: %w", err)
	}
	if err := o.sessions.Touch(ctx, sessionID, time.Now().UTC()); err != nil {
		return ChatTurnResult{}, fmt.Errorf("touch session: %w", err)
	}
	o.events.Record(ctx, store.CreateEventParams{
		SessionID: sessionID,
		TurnID:    turn.ID,
		Type:      domain.EventTypeTurnCompleted,
		Summary:   completedTurn.Status,
	})

	return ChatTurnResult{
		SessionID:     sessionID,
		TurnID:        completedTurn.ID,
		TurnIndex:     completedTurn.TurnIndex,
		AssistantText: completedTurn.AssistantOutput,
	}, nil
}

// buildHistory 将已持久化的 messages 转换成模型可消费的消息序列。
func buildHistory(storedMessages []domain.Message) []ChatMessage {
	// Phase 3 开始，历史上下文优先从 message transcript 重建，
	// 为后续工具调用和更细粒度的执行记录留出空间。
	messages := make([]ChatMessage, 0, len(storedMessages))
	for _, message := range storedMessages {
		if strings.TrimSpace(message.Content) == "" {
			continue
		}

		switch message.Role {
		case domain.MessageRoleUser, domain.MessageRoleAssistant:
			messages = append(messages, ChatMessage{
				Role:    message.Role,
				Content: message.Content,
			})
		}
	}

	return messages
}

// sessionTitleFromInput 基于首轮输入生成简短 session 标题。
func sessionTitleFromInput(input string) string {
	const maxLen = 48

	input = strings.TrimSpace(input)
	if len(input) <= maxLen {
		return input
	}

	return strings.TrimSpace(input[:maxLen]) + "..."
}
