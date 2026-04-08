# CLI Agent MVP Architecture

## 当前范围

当前实现已覆盖前三个阶段：

1. 搭好独立 Go CLI 项目骨架
2. 打通基于 Eino 的最小终端聊天链路
3. 增加 runtime boundary
4. 增加 SQLite session / turn 持久化
5. 增加 message transcript 持久化
6. 增加 tool call / tool result 的基础数据结构

## 分层

- `cmd/agent`
  - CLI 入口
- `internal/cli`
  - Cobra 命令与终端渲染
- `internal/app`
  - 配置加载与应用启动装配
- `internal/eino`
  - Eino 模型配置、agent 工厂、runner 适配和 callback bridge
- `internal/runtime`
  - ChatTurn request/result 与 orchestrator
- `internal/store`
  - SQLite 初始化与 session/turn/message/tool repo
- `internal/domain`
  - Session / Turn / Message / Tool / Task 领域模型

## Runtime 与 Callback 的职责边界

当前设计把“业务运行时状态”和“底层执行事件”分开放置：

- `runtime/orchestrator`
  - 负责 session 生命周期
  - 负责 turn 生命周期
  - 负责 transcript message 主记录
  - 决定一次用户请求如何被组织成完整回合
- `eino/callback_bridge`
  - 负责承接模型/工具执行过程中的事件
  - 适合作为 tool started / completed / failed 这类执行记录的统一入口
  - 当前 Phase 3 先保留为安全占位，避免过早把业务编排逻辑塞进 callback

简单说：

```text
业务状态归 runtime
执行事件归 callback
```

## 当前执行流

```text
agent chat
  -> load env config
  -> bootstrap app
  -> open sqlite db and apply migration
  -> create runtime orchestrator
  -> start terminal REPL
  -> create/load session
  -> persist turn
  -> persist user message
  -> send recent message history + user input to model
  -> persist assistant message
  -> print session id and assistant output
```

## 暂未实现

- stop policy
- inspect / status / export
