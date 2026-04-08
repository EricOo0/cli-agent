package eino

import (
	"context"
	"fmt"
	"strings"

	"github.com/bytedance/cli-agent/internal/domain"
	"github.com/bytedance/cli-agent/internal/tools"
	"github.com/cloudwego/eino-ext/components/model/openai"
	"github.com/cloudwego/eino/components/model"
	"github.com/cloudwego/eino/schema"
)

type chatModel interface {
	Generate(ctx context.Context, input []*schema.Message, opts ...model.Option) (*schema.Message, error)
	BindTools(tools []*schema.ToolInfo) error
}

type Agent struct {
	chatModel    chatModel
	systemPrompt string
	tools        *tools.Registry
	maxToolSteps int
}

func NewAgent(ctx context.Context, cfg ModelConfig, registry *tools.Registry) (*Agent, error) {
	if err := cfg.Validate(); err != nil {
		return nil, err
	}

	modelInstance, err := openai.NewChatModel(ctx, &openai.ChatModelConfig{
		APIKey:  cfg.APIKey,
		Model:   cfg.Model,
		BaseURL: cfg.BaseURL,
		Timeout: cfg.Timeout,
	})
	if err != nil {
		return nil, fmt.Errorf("create openai-compatible chat model: %w", err)
	}

	if registry != nil {
		infos, err := registry.ToolInfos(ctx)
		if err != nil {
			return nil, fmt.Errorf("load tool infos: %w", err)
		}
		if len(infos) > 0 {
			if err := modelInstance.BindTools(infos); err != nil {
				return nil, fmt.Errorf("bind tools: %w", err)
			}
		}
	}

	maxToolSteps := cfg.MaxToolSteps
	if maxToolSteps <= 0 {
		maxToolSteps = 8
	}

	return &Agent{
		chatModel:    modelInstance,
		systemPrompt: cfg.SystemPrompt,
		tools:        registry,
		maxToolSteps: maxToolSteps,
	}, nil
}

func (a *Agent) Reply(ctx context.Context, history []*schema.Message, execCtx tools.ExecutionContext) (*schema.Message, error) {
	messages := make([]*schema.Message, 0, len(history)+1)
	if a.systemPrompt != "" {
		messages = append(messages, schema.SystemMessage(a.systemPrompt))
	}
	messages = append(messages, history...)

	for step := 0; step < a.maxToolSteps; step++ {
		response, err := a.chatModel.Generate(ctx, messages)
		if err != nil {
			return nil, err
		}
		if response == nil {
			return nil, fmt.Errorf("model returned no response")
		}

		if len(response.ToolCalls) > 0 && strings.TrimSpace(response.Content) != "" {
			tools.EmitTranscriptEvent(ctx, tools.TranscriptEvent{
				Role:    domain.MessageRoleAssistant,
				Content: response.Content,
			})
		}

		messages = append(messages, response)

		if len(response.ToolCalls) == 0 || a.tools == nil {
			return response, nil
		}

		for _, call := range response.ToolCalls {
			toolMessage, err := a.tools.Execute(ctx, execCtx, call)
			if err != nil {
				return nil, err
			}
			messages = append(messages, toolMessage)
		}
	}

	return nil, fmt.Errorf("tool loop exceeded max steps %d", a.maxToolSteps)
}
