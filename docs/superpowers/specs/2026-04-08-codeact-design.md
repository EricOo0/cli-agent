# CodeAct 能力设计

## 目标

为 cli-agent 增加 CodeAct 能力：解锁全能 shell 执行、新增精确文件编辑工具、引入按工具分级的用户确认机制。使 agent 具备类似 Claude Code 的代码执行与修改能力。

## 设计决策

- **方案选择**：权限层嵌入 Registry（方案 A），而非 Orchestrator。原因：权限确认是工具执行的前置步骤，Registry 已是工具调用的统一入口，改动最集中、分层最清晰。
- **Orchestrator 无感知**：不改编排层，不改 Eino 层，不改数据库 schema。

## 一、权限模型

### 权限级别

| 级别 | 行为 | 适用工具 |
|------|------|----------|
| `auto` | 直接执行，不问用户 | `read_file`, `todo_write` |
| `confirm` | 展示参数，等用户确认后执行 | `write_file`, `edit_file`, `shell` |

未注册工具默认 `confirm`。

### ApprovalHandler 接口

```go
type PermissionLevel int

const (
    PermissionAuto    PermissionLevel = iota
    PermissionConfirm
)

type ApprovalRequest struct {
    ToolName  string
    ArgsJSON  string
    Editable  bool   // 仅 shell 为 true
}

type ApprovalResult struct {
    Approved   bool
    EditedArgs string // 用户编辑后的参数 JSON，未编辑则为空
}

type ApprovalHandler func(ctx context.Context, req ApprovalRequest) (ApprovalResult, error)
```

### 默认权限配置

```go
var defaultPermissions = map[string]PermissionLevel{
    "read_file":  PermissionAuto,
    "todo_write": PermissionAuto,
    "write_file": PermissionConfirm,
    "edit_file":  PermissionConfirm,
    "shell":      PermissionConfirm,
}
```

## 二、Registry.Execute 拦截流程

在现有 `Execute` 方法中，"记录 tool start"之前插入权限检查：

```
tool call 进入 Execute()
  → 查工具是否注册
  → 查权限级别
  → if auto: 继续执行
  → if confirm:
      → 构造 ApprovalRequest（shell 时 Editable=true）
      → 调用 ApprovalHandler
      → 拒绝: 返回 "user denied execution" tool message，记录 failed 事件
      → 编辑了参数: 用 EditedArgs 替换原参数
      → 确认: 继续执行
  → 记录 tool start
  → 执行工具
  → 记录 tool result
```

关键行为：
- 用户拒绝不是 error，是正常 tool message 返回给模型
- 参数编辑仅 shell 开放（`Editable=true`）
- `ApprovalHandler` 为 nil 时，所有工具降级为 auto（兼容非交互场景）

## 三、edit_file 工具

新增工具，支持两种编辑模式：

### 输入

```go
type editFileInput struct {
    Path      string `json:"path"`
    // 模式一：精确字符串替换
    OldString string `json:"old_string,omitempty"`
    NewString string `json:"new_string,omitempty"`
    // 模式二：行号范围替换
    StartLine int    `json:"start_line,omitempty"`
    EndLine   int    `json:"end_line,omitempty"`
    Content   string `json:"content,omitempty"`
}
```

### 模式判断

- `old_string` 非空 → 字符串替换模式
- `start_line` > 0 → 行号替换模式
- 两个都填或都没填 → 报错

### 输出

```go
type editFileOutput struct {
    OK           bool   `json:"ok"`
    Path         string `json:"path"`
    Mode         string `json:"mode"`          // "string_replace" 或 "line_replace"
    LinesChanged int    `json:"lines_changed"`
}
```

### 约束

- 字符串替换模式：`old_string` 必须在文件中唯一匹配，否则报错
- 行号替换模式：超出文件行数范围则报错
- 文件不存在则报错（创建文件用 `write_file`）

## 四、shell 工具改造

### 变更

- 去掉白名单限制
- 输入从 `Command` + `Args[]` 改为单个 `Command` 字符串
- 通过 `sh -c` 执行，支持管道、重定向等 shell 特性

### 输入

```go
type shellInput struct {
    Command string `json:"command" jsonschema:"description=要执行的完整 shell 命令"`
    Workdir string `json:"workdir,omitempty" jsonschema:"description=相对工作区的执行目录"`
}
```

### 执行方式

```go
cmd := exec.CommandContext(ctx, "sh", "-c", input.Command)
```

### 输出

保持现有 `shellOutput` 结构不变（`ok`、`exit_code`、`stdout`、`stderr`、`truncated`）。

## 五、CLI 层确认交互

由 `cli/chat.go` 实现 `ApprovalHandler` 闭包，注入到 Registry。

### shell 确认（可编辑）

```
🔧 shell> echo "hello" >> output.txt
  [y] 执行  [n] 跳过  [e] 编辑命令: 
```

输入 `e` 后：

```
  编辑命令> echo "hello world" >> output.txt
  [y] 执行  [n] 跳过: 
```

### write_file / edit_file 确认

```
🔧 write_file> path/to/file.go (overwrite, 128 bytes)
  [y] 执行  [n] 跳过: 

🔧 edit_file> path/to/file.go (string_replace)
  - old: "func foo() {"
  + new: "func bar() {"
  [y] 执行  [n] 跳过: 
```

### auto 类工具

不打断，保持现有 tool event 输出。

## 六、改动范围

| 文件 | 改动类型 |
|------|----------|
| `internal/tools/context.go` | 修改：新增权限类型和 ApprovalHandler 定义 |
| `internal/tools/registry.go` | 修改：新增 permissionMap、approvalHandler，Execute 中插入权限拦截 |
| `internal/tools/shell_tool.go` | 修改：去白名单，改 sh -c 执行 |
| `internal/tools/edit_file_tool.go` | 新增：双模式编辑工具 |
| `internal/cli/chat.go` | 修改：实现 ApprovalHandler 闭包 |
| `internal/app/bootstrap.go` | 修改：传递 ApprovalHandler 和权限配置 |

不改动：`orchestrator.go`、`eino/` 层、数据库 schema、`read_file_tool.go`、`write_file_tool.go`、`todo_write_tool.go`。

## 七、验证方式

手动验收：

1. `read_file` — 自动执行，不弹确认
2. `shell` — 弹确认，测试 y/n/e 三条路径
3. `edit_file` — 字符串替换模式和行号替换模式各跑一遍
4. `write_file` — 弹确认，测试 y/n
5. 用户拒绝后模型收到 denied 信息，能调整行为
