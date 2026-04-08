package eino

import (
	"context"
	"fmt"
	"strings"

	"github.com/bytedance/cli-agent/internal/runtime"
	"github.com/bytedance/cli-agent/internal/tools"
	"github.com/cloudwego/eino/schema"
)

type ChatRunner struct {
	agent *Agent
}

// NewChatRunner 创建一个无状态的 Eino 聊天执行器。
//
// 入参:
//   - agent: 已完成模型配置的底层 Agent。
//
// 返回:
//   - *ChatRunner: 通过外部传入 history 执行对话的适配器。
func NewChatRunner(agent *Agent) *ChatRunner {
	return &ChatRunner{agent: agent}
}

// Reply 调用底层模型生成回复。
//
// 入参:
//   - ctx: 本次模型调用的上下文。
//   - history: 已按时间顺序排好的历史消息列表。
//   - input: 当前用户输入。
//
// 返回:
//   - string: 模型返回的 assistant 文本。
//   - error: 当输入为空、模型调用失败或模型返回空内容时返回错误。
func (r *ChatRunner) Reply(ctx context.Context, history []runtime.ChatMessage, sessionID string, turnID string, input string) (string, error) {
	input = strings.TrimSpace(input)
	if input == "" {
		return "", fmt.Errorf("input cannot be empty")
	}

	messages := make([]*schema.Message, 0, len(history)+1)
	for _, message := range history {
		switch message.Role {
		case runtime.ChatRoleUser:
			messages = append(messages, schema.UserMessage(message.Content))
		case runtime.ChatRoleAssistant:
			messages = append(messages, schema.AssistantMessage(message.Content, nil))
		}
	}

	messages = append(messages, schema.UserMessage(input))

	response, err := r.agent.Reply(ctx, messages, tools.ExecutionContext{
		SessionID: sessionID,
		TurnID:    turnID,
	})
	if err != nil {
		return "", fmt.Errorf("generate reply: %w", err)
	}
	if response == nil {
		return "", fmt.Errorf("model returned no response")
	}

	reply := strings.TrimSpace(response.Content)
	if reply == "" {
		return "", fmt.Errorf("model returned an empty response")
	}

	return reply, nil
}
