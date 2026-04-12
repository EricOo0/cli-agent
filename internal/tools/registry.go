package tools

import (
	"context"
	"fmt"
	"strings"

	"github.com/bytedance/cli-agent/internal/domain"
	"github.com/bytedance/cli-agent/internal/store"
	einotool "github.com/cloudwego/eino/components/tool"
	"github.com/cloudwego/eino/schema"
)

// ToolEventRecorder 描述工具执行事件的记录能力。
type ToolEventRecorder interface {
	RecordToolStart(ctx context.Context, params store.CreateToolCallParams) (domain.ToolCall, error)
	RecordToolResult(ctx context.Context, callID string, params store.CreateToolResultParams) (domain.ToolResult, error)
}

// DefaultPermissions 返回默认的工具权限配置。
var DefaultPermissions = map[string]PermissionLevel{
	"read_file":       PermissionAuto,
	"shell_status":    PermissionAuto,
	"skills_list":     PermissionAuto,
	"skills_search":   PermissionAuto,
	"skill_load":      PermissionAuto,
	"todo_write":      PermissionAuto,
	"write_file":      PermissionConfirm,
	"edit_file":       PermissionConfirm,
	"shell_interrupt": PermissionConfirm,
	"shell_reset":     PermissionConfirm,
	"shell":           PermissionConfirm,
}

// Registry 负责维护工具定义、执行入口以及工具记录桥接。
type Registry struct {
	tools       map[string]einotool.InvokableTool
	bridge      ToolEventRecorder
	permissions map[string]PermissionLevel
	approval    ApprovalHandler
}

// NewRegistry 创建工具注册表。
//
// permissions 为工具权限映射，为 nil 时使用 DefaultPermissions。
// approval 为用户确认回调，为 nil 时所有工具降级为 auto。
func NewRegistry(bridge ToolEventRecorder, permissions map[string]PermissionLevel, approval ApprovalHandler, tools ...einotool.InvokableTool) (*Registry, error) {
	if permissions == nil {
		permissions = DefaultPermissions
	}

	registry := &Registry{
		tools:       make(map[string]einotool.InvokableTool, len(tools)),
		bridge:      bridge,
		permissions: permissions,
		approval:    approval,
	}

	for _, tool := range tools {
		if tool == nil {
			continue
		}
		info, err := tool.Info(context.Background())
		if err != nil {
			return nil, fmt.Errorf("load tool info: %w", err)
		}
		registry.tools[info.Name] = tool
	}

	return registry, nil
}

// ToolInfos 返回当前注册工具的 schema 定义。
func (r *Registry) ToolInfos(ctx context.Context) ([]*schema.ToolInfo, error) {
	infos := make([]*schema.ToolInfo, 0, len(r.tools))
	for _, tool := range r.tools {
		info, err := tool.Info(ctx)
		if err != nil {
			return nil, fmt.Errorf("load tool info: %w", err)
		}
		infos = append(infos, info)
	}

	return infos, nil
}

// Execute 执行一次模型发起的工具调用，并返回可继续喂给模型的 tool message。
func (r *Registry) Execute(ctx context.Context, execCtx ExecutionContext, call schema.ToolCall) (*schema.Message, error) {
	tool, ok := r.tools[call.Function.Name]
	if !ok {
		failure := formatToolFailureForModel(call.Function.Name, fmt.Sprintf("tool %q is not registered", call.Function.Name))
		EmitToolEvent(ctx, ToolEvent{
			Type:    ToolEventFailed,
			Tool:    call.Function.Name,
			Summary: summarizeToolCall(call.Function.Name, call.Function.Arguments),
			Error:   failure,
		})
		return schema.ToolMessage(failure, call.ID, schema.WithToolName(call.Function.Name)), nil
	}

	// 权限拦截：confirm 级别的工具需要用户确认后才能执行。
	args := call.Function.Arguments
	if r.approval != nil && r.permissionFor(call.Function.Name) == PermissionConfirm {
		result, err := r.approval(ctx, ApprovalRequest{
			ToolName: call.Function.Name,
			ArgsJSON: args,
			Editable: call.Function.Name == "shell",
		})
		if err != nil {
			return nil, fmt.Errorf("approval handler: %w", err)
		}
		if !result.Approved {
			denied := fmt.Sprintf("tool %s: user denied execution", call.Function.Name)
			EmitToolEvent(ctx, ToolEvent{
				Type:    ToolEventFailed,
				Tool:    call.Function.Name,
				Summary: summarizeToolCall(call.Function.Name, args),
				Error:   "user denied",
			})
			return schema.ToolMessage(denied, call.ID, schema.WithToolName(call.Function.Name)), nil
		}
		if result.EditedArgs != "" {
			args = result.EditedArgs
		}
	}

	EmitToolEvent(ctx, ToolEvent{
		Type:    ToolEventStarted,
		Tool:    call.Function.Name,
		Summary: summarizeToolCall(call.Function.Name, args),
	})

	callRecord, err := r.bridge.RecordToolStart(ctx, store.CreateToolCallParams{
		SessionID: execCtx.SessionID,
		TurnID:    execCtx.TurnID,
		ToolName:  call.Function.Name,
		InputJSON: args,
		Status:    domain.ToolCallStatusStarted,
	})
	if err != nil {
		return nil, fmt.Errorf("record tool start: %w", err)
	}

	output, runErr := tool.InvokableRun(WithExecutionContext(ctx, execCtx), args)
	if runErr != nil {
		_, recordErr := r.bridge.RecordToolResult(ctx, callRecord.ID, store.CreateToolResultParams{
			SessionID:  execCtx.SessionID,
			TurnID:     execCtx.TurnID,
			ToolName:   call.Function.Name,
			ToolCallID: callRecord.ID,
			Status:     domain.ToolCallStatusFailed,
			ErrorText:  runErr.Error(),
		})
		EmitToolEvent(ctx, ToolEvent{
			Type:    ToolEventFailed,
			Tool:    call.Function.Name,
			Summary: summarizeToolCall(call.Function.Name, args),
			Error:   runErr.Error(),
		})
		if recordErr != nil {
			return nil, fmt.Errorf("tool %s failed: %v; additionally failed to record tool result: %w", call.Function.Name, runErr, recordErr)
		}
		return schema.ToolMessage(formatToolFailureForModel(call.Function.Name, runErr.Error()), call.ID, schema.WithToolName(call.Function.Name)), nil
	}

	_, err = r.bridge.RecordToolResult(ctx, callRecord.ID, store.CreateToolResultParams{
		SessionID:  execCtx.SessionID,
		TurnID:     execCtx.TurnID,
		ToolName:   call.Function.Name,
		ToolCallID: callRecord.ID,
		Status:     domain.ToolCallStatusCompleted,
		OutputText: output,
	})
	if err != nil {
		return nil, fmt.Errorf("record tool result: %w", err)
	}

	EmitToolEvent(ctx, ToolEvent{
		Type:    ToolEventCompleted,
		Tool:    call.Function.Name,
		Summary: summarizeToolCall(call.Function.Name, args),
		Output:  output,
	})

	return schema.ToolMessage(output, call.ID, schema.WithToolName(call.Function.Name)), nil
}

// permissionFor 返回指定工具的权限级别，未注册的工具默认 confirm。
func (r *Registry) permissionFor(toolName string) PermissionLevel {
	if level, ok := r.permissions[toolName]; ok {
		return level
	}
	return PermissionConfirm
}

func formatToolFailureForModel(toolName string, raw string) string {
	reason := strings.TrimSpace(raw)
	if reason == "" {
		reason = "unknown error"
	}

	if idx := strings.LastIndex(reason, "err="); idx >= 0 {
		reason = strings.TrimSpace(reason[idx+4:])
	}

	return fmt.Sprintf("tool %s failed: %s", toolName, reason)
}
