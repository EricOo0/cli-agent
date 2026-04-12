# CLI Agent

`cli-agent` 是一个本地优先的 Go 命令行 AI Agent MVP。  
当前已经具备这些能力：

- 终端交互式聊天
- 基于 Eino + OpenAI 兼容接口的模型调用
- 本地 SQLite 持久化 `session / turn / message / tool / task / event`
- 基础工具调用
- 基础 stop policy
- 本地 `status / inspect / export` 可观测命令
- 内置 Agent 角色：默认助手、股票技术面、股票基本面与消息面、股票板块分析
- 项目级 skills：扫描 `./skills/*/SKILL.md`，支持搜索、加载和按需使用资源
- 长活 shell session：同一 chat session 内保留 `cd` / `export` / `source` 等 shell 状态

## 系统架构

```text
┌─────────────────────────────────────────────────────────────────┐
│                        CLI Layer (cli/)                         │
│                                                                 │
│  ┌──────────────┐   ┌──────────────────────────────────────┐    │
│  │  REPL Loop   │   │       ApprovalHandler 用户确认       │    │
│  │  (chat.go)   │──▶│  y: 执行 / n: 跳过 / e: 编辑命令   │    │
│  └──────┬───────┘   └──────────────────┬───────────────────┘    │
│         │                              │ 回调                    │
└─────────┼──────────────────────────────┼────────────────────────┘
          │                              │
          ▼                              │
┌─────────────────────────────────────────────────────────────────┐
│                    Runtime Layer (runtime/)                      │
│                                                                 │
│  ┌──────────────┐  ┌─────────────┐  ┌────────────────────┐     │
│  │ Orchestrator │  │ Stop Policy │  │ Progress Tracker   │     │
│  │  session /   │  │  continue / │  │  任务快照 /        │     │
│  │  turn 管理   │  │  stalled /  │  │  进展签名          │     │
│  └──────┬───────┘  │  complete   │  └────────────────────┘     │
│         │          └─────────────┘                               │
└─────────┼───────────────────────────────────────────────────────┘
          │
          ▼
┌─────────────────────────────────────────────────────────────────┐
│                     Tool Layer (tools/)                          │
│                                                                 │
│  ┌────────────────────────────────────────────────────────┐     │
│  │              Registry (统一执行入口)                    │     │
│  │                                                        │     │
│  │  tool call ──▶ 权限检查 ──▶ confirm? ──▶ 回调 CLI     │     │
│  │                   │                        │           │     │
│  │                   │ auto                   │ approved  │     │
│  │                   ▼                        ▼           │     │
│  │              执行工具 ◀─────────────────────            │     │
│  └────────────────────────────────────────────────────────┘     │
│                                                                 │
│  ┌────────────┐ ┌────────────┐ ┌───────────┐ ┌─────────────┐  │
│  │ read_file  │ │ write_file │ │ edit_file │ │    shell    │  │
│  │  (auto)    │ │ (confirm)  │ │ (confirm) │ │(confirm+session)││
│  └────────────┘ └────────────┘ └───────────┘ └─────────────┘  │
│  ┌────────────┐                                                 │
│  │ todo_write │                                                 │
│  │  (auto)    │                                                 │
│  └────────────┘                                                 │
│  ┌──────────────┐ ┌────────────────┐ ┌──────────────┐           │
│  │ shell_status │ │ shell_interrupt│ │ shell_reset  │           │
│  │   (auto)     │ │   (confirm)    │ │  (confirm)   │           │
│  └──────────────┘ └────────────────┘ └──────────────┘           │
└─────────────────────────────────────────────────────────────────┘
          │
          ▼
┌─────────────────────────────────────────────────────────────────┐
│                      Eino Layer (eino/)                         │
│                                                                 │
│  ┌────────────────┐ ┌─────────────────┐ ┌──────────────────┐   │
│  │ Agent Factory  │ │ Runner Adapter  │ │ Callback Bridge  │   │
│  │ 构建 Eino 模型 │ │ Reply() 适配    │ │ 执行事件桥接     │   │
│  └────────────────┘ └─────────────────┘ └──────────────────┘   │
└─────────────────────────────────────────────────────────────────┘
          │
          ▼
┌─────────────────────────────────────────────────────────────────┐
│                    Store Layer (store/)                          │
│                           SQLite                                │
│                                                                 │
│    sessions │ turns │ messages │ tool_calls │ tasks │ events    │
└─────────────────────────────────────────────────────────────────┘
```

## 当前能力

```text
+-------------------+--------------------------------------------------+
| 能力模块          | 当前状态                                         |
+-------------------+--------------------------------------------------+
| 聊天              | 已支持                                           |
| OpenAI 兼容模型   | 已支持                                           |
| session / turn    | 已持久化                                         |
| transcript        | 已持久化                                         |
| tool 调用         | 已支持基础工具与长活 shell session               |
| task 跟踪         | 已支持 todo_write                                |
| stop policy       | 已支持规则版 continue / stalled / ask_user / complete |
| status / inspect  | 已支持                                           |
| export            | 已支持导出 JSON                                  |
+-------------------+--------------------------------------------------+
```

## 项目 Skills

项目级 skill 以目录组织，推荐结构如下：

```text
skills/
  stock-research/
    SKILL.md
    scripts/
```

`SKILL.md` 使用 frontmatter 描述元信息，最少包含 `name` 和 `description`：

```markdown
---
name: stock-research
description: 股票研究的项目级 skill
---

# stock-research
```

聊天时会扫描 `./skills`，并注入前 5 个匹配 skill 的摘要；需要完整 skill 内容时，显式调用 `skill_load`。`scripts/` 下的脚本不会自动执行，shell 相关操作仍然需要确认。

## 运行前提

- 本机已安装 Go
- 当前目录就是项目根目录
- 你有一个可用的 OpenAI 兼容接口

当前仓库默认用：

```text
go run ./cmd/agent ...
```

## 环境变量

聊天命令需要这些环境变量：

```bash
export AGENT_PROVIDER=openai-compatible
export AGENT_BASE_URL='https://your-openai-compatible-endpoint/v1'
export AGENT_API_KEY='your-api-key'
export AGENT_MODEL='your-model-id'
export AGENT_TIMEOUT=2m
export AGENT_DB_PATH=.cli-agent/agent.db
# Optional: appended after the selected built-in Agent prompt.
export AGENT_SYSTEM_PROMPT='Always answer in concise Chinese and call out missing data.'
```

也可以直接查看模板：

```bash
go run ./cmd/agent config env
```

说明：

- `AGENT_DB_PATH` 不仅用于 `chat`，也用于 `status / inspect / export`
- `AGENT_SYSTEM_PROMPT` 是追加约束；默认系统提示词来自内置 `default` Agent
- `status / inspect / export` 只依赖本地 SQLite，不依赖模型配置
- `chat` 需要完整模型配置

## 快速开始

查看帮助：

```bash
go run ./cmd/agent --help
```

启动聊天：

```bash
go run ./cmd/agent chat
```

退出：

```text
exit
```

或：

```text
quit
```

正常情况下你会看到类似输出：

```text
chat ready; type `exit` or `quit` to leave
> assistant> ...
```

如果模型触发工具调用，还会看到类似：

```text
assistant> 我先更新一下任务列表。
tool> start todo_write {"items":[...]}
tool> done  todo_write
assistant> 任务已经更新完成。
```

如果模型触发长活 shell session，还可能看到类似：

```text
tool> start shell {"command":"cd internal && pwd"}
tool> done  shell
assistant> shell 已进入 internal 目录。
tool> start shell {"command":"sleep 30"}
tool> done  shell
assistant> 命令仍在运行，我先查看状态。
tool> start shell_status {}
tool> done  shell_status
```

## 可用命令

### `chat`

进入 REPL，和 agent 对话：

```bash
go run ./cmd/agent chat
```

启动指定 Agent：

```bash
go run ./cmd/agent chat --agent tech
```

长活 shell 语义：

- 同一个 `chat` session 内，`shell` 会保留 `cd` / `export` / `source` 的副作用
- 长命令默认先短等待，再返回 `running`
- 需要继续观察时，用 `shell_status`
- 需要中断当前命令时，用 `shell_interrupt`
- 需要丢弃当前 shell 状态时，用 `shell_reset`

### `agents`

查看内置 Agent：

```bash
go run ./cmd/agent agents
```

内置 Agent：

| 名称 | 别名 | 用途 |
|------|------|------|
| `default` | - | 通用终端助手 |
| `stock-tech` | `tech` | 股票行情技术面分析 |
| `stock-fundamental` | `fund` | 股票基本面与消息面分析 |
| `stock-sector` | `sector` | 股票板块分析 |

### `skills`

列出可用的项目级 skills：

```bash
go run ./cmd/agent skills list
```

按关键词搜索 skills：

```bash
go run ./cmd/agent skills search 股票
```

查看指定 skill 的摘要与内容入口：

```bash
go run ./cmd/agent skills show stock-research
```

### `status`

查看最近一个 session 的概要状态：

```bash
AGENT_DB_PATH=.cli-agent/agent.db go run ./cmd/agent status
```

查看指定 session：

```bash
AGENT_DB_PATH=.cli-agent/agent.db go run ./cmd/agent status --session sess_xxx
```

输出示例：

```text
session> sess_xxx
status> active
turns> 3
messages> 8
tasks> open=0 running=1 blocked=0 done=2
tools> 4
events> 12
```

### `inspect`

查看某个 session 的最近消息、工具、任务、事件：

```bash
AGENT_DB_PATH=.cli-agent/agent.db go run ./cmd/agent inspect --limit 20
```

查看指定 session：

```bash
AGENT_DB_PATH=.cli-agent/agent.db go run ./cmd/agent inspect --session sess_xxx --limit 20
```

### `export`

导出某个 session 的 inspect 视图到本地 JSON：

```bash
AGENT_DB_PATH=.cli-agent/agent.db go run ./cmd/agent export --limit 50
```

输出示例：

```text
export> .cli-agent/artifacts/session-sess_xxx-20260401T110039Z.json
```

## 当前工具

当前已经注册的工具如下：

```text
+-------------+----------------------------------------------------+
| 工具名      | 说明                                               |
+-------------+----------------------------------------------------+
| read_file   | 读取工作区内文本文件                               |
| write_file  | 写入工作区内文本文件                               |
| shell       | 在当前 chat session 的长活 shell 中执行命令        |
| shell_status| 查看当前 shell session 状态                        |
| shell_interrupt | 尝试中断当前运行中的 shell 命令                 |
| shell_reset | 重置当前 shell session                             |
| todo_write  | 覆盖写入当前 session 的任务列表                    |
+-------------+----------------------------------------------------+
```

### 长活 Shell

当前 `shell` 已升级为长活 shell session：

- 同一个 chat session 绑定一个 shell session
- `shell` 仍然需要确认
- `shell_status` 用于查看当前 shell 是否 `no_session / idle / running / broken`
- `shell_interrupt` 优先尝试中断当前前台命令并保留 shell 状态
- `shell_reset` 会丢弃当前 shell session 的状态并重建一个新的 shell

第一版不保证 `vim`、`less`、交互式 Python REPL 这类程序的完整体验。

### 工具使用建议

模型会自己判断要不要调用工具，但如果你想提高命中率，建议直接说清楚：

```text
请使用 read_file 读取 README.md 后再总结。
```

```text
请先用 shell 查看当前目录结构，再告诉我下一步怎么做。
```

```text
请把当前任务列表更新为：
1. 阅读 README，状态 running
2. 总结架构，状态 open
```

## 数据落盘位置

默认 SQLite 路径：

```text
.cli-agent/agent.db
```

当前数据库里会保存这些数据：

- `sessions`
- `turns`
- `messages`
- `tool_calls`
- `tool_results`
- `tasks`
- `events`

导出文件默认放在：

```text
.cli-agent/artifacts
```

## 运行时行为说明

### turn 是什么

当前实现里，一次“用户输入 -> agent 执行 -> 最终 assistant 回复”算一个 `turn`。

如果一个 turn 中间发生了工具调用，则会进一步拆出：

- user message
- 中间 assistant message
- tool call / tool result
- 最终 assistant message

### stop policy

当前是规则版 stop policy，主要做这些事：

- 有 `open / running` 任务时，不允许轻易结束
- assistant 口头说“完成了”但缺少证据时，会继续追打一轮
- 连续两轮都没有新的有效进展时，会转成 `stalled`

典型 stalled 输出会类似：

```text
当前流程已进入 stalled 状态，自动继续不会产生新的有效进展。
原因：连续两轮 stop-policy 判断都没有观察到新的有效进展。
```

## 已知限制

- 当前使用 `go run` 方式运行，没有独立打包脚本
- `inspect` 目前已经能看消息、工具、任务、事件，但展示仍然偏朴素
- `tool message` 本身还没有完整纳入 transcript，只是通过 `tool_calls / tool_results / tool events` 暴露
- 长活 shell session 会保留 `cd/export/source` 等状态，但交互式程序支持仍有限
- 当前 stop policy 是规则版，不是更强的策略引擎
- 当前 `status` 的 `turns` 数量是基于消息数估算的，适合 MVP 阶段使用

## 建议使用方式

如果你只是想正常使用这个 agent，建议按下面顺序：

1. 配好模型环境变量
2. 运行 `go run ./cmd/agent chat`
3. 先测试一轮简单问答
4. 再测试一轮明确要求调用工具的任务
5. 用 `status` 和 `inspect` 查看本地运行轨迹
6. 用 `export` 导出某个 session 结果

## 相关文件

关键入口：

- [main.go](/Users/bytedance/GolandolandProjects/cli-Agent/cmd/agent/main.go)
- [root.go](/Users/bytedance/GolandolandProjects/cli-Agent/internal/cli/root.go)
- [chat.go](/Users/bytedance/GolandolandProjects/cli-Agent/internal/cli/chat.go)
- [bootstrap.go](/Users/bytedance/GolandolandProjects/cli-Agent/internal/app/bootstrap.go)
- [mvp.md](/Users/bytedance/GolandolandProjects/cli-Agent/docs/architecture/mvp.md)
