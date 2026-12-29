# Rei 待办清单（TODO）

- 生成日期：2026-10-27
- 来源：与 `pd_eng/agent-development-kit-g`（ADK：内网契约层 + 运行时）对照阅读，结合本仓源码通读（v0.9.8，45 次提交）
- 文档索引：[docs/README.md](README.md)；契约化演进设计见 [design/contract-first-adk.md](design/contract-first-adk.md)
- 范围：只记录「当前实现可验证的缺口」与「值得补的能力」；HTTP / UI / 多租户 / 调度等已明确划给宿主的项不在此列
- 状态约定：`pending` / `in_progress` / `done` / `cancelled`
- 优先级：P0（正确性 / 生产可用）> P1（能力补全）> P2（工程化）

## 一览

| 编号 | 优先级 | 状态 | 任务 | 现状与证据 | 验收标准 |
|---|---|---|---|---|---|
| R-1 | P0 | done | 截断终态必须与自然结束区分 | `finish=length` 且续写用尽时落到 `core.FinishStop`（`agents/loop.go:367-374`）；`core/usage.go:42-46` 也没有 length / truncated 取值 | 新增 `core.FinishTruncated`；`WithMaxContinuations(0)` + length 必须报 truncated；默认续写耗尽后仍为 length 也报 truncated |
| R-2 | P0 | done | 补一组最小日志（默认静默） | 全仓零日志（无 logger 包、无 `log` 引用）；后台任务投递（`session/session.go:356`）、MCP 失败冷却（`mcp/manager.go:132-140`）、持久化失败（`session/session.go:324-341`）只有事件 | 可选注入 `*slog.Logger`（默认 discard）；上述三处兜底路径各有一条 Warn/Error；未注入时零输出、现有测试不变 |
| R-3 | P1 | pending | 非流式降级路径 | AgentLoop 只走 `provider.Stream`（`agents/stream.go:30`）；`provider.Complete`（`provider/openai.go:383`）仅服务压缩，不支持 SSE 的网关无法接入 | 新增 `agents.WithNonStreaming()`（或在 Provider 上加可选 `Completer`）；除正文聚合为单帧外，事件序列与流式一致 |
| R-4 | P1 | pending | 轮次聚合对象 | `Session.Run` 只返回 error（`session/session.go:211`），`RunResult` 不外露；宿主（尤其 Web）需自行从事件拼本轮消息与摘要位置 | 一次含 2 个工具调用的运行可拿到 `[user, assistant(tool_calls), tool, tool, assistant]` 与摘要索引（无压缩为 -1），顺序满足 OpenAI 回放要求 |
| R-5 | P1 | pending | 用户命令阶段 | 仓内没有 Command 概念，用户侧指令只能靠宿主改状态或塞 user 消息 | `session.Command` 接口 + `WithCommands()`，在 `RunStream` 之前执行；结果以事件上报；命令失败不阻断 |
| R-6 | P1 | pending | 长期记忆注入点 | 系统提示只有 base + instructions + extra（`agents/prompt.go:22`、`agents/context.go`），无 LTM 概念 | 固定位置注入 LTM（system 之后、历史之前）；单测断言字节顺序 |
| R-7 | P2 | pending | 安全模型文档化 | 审批默认关闭，需显式 `WithHumanApproval`（`session/session.go:80-83`、`:253-257`）；`bash` 只是静态正则拦截（`tools/builtin/bash.go:35-64`），README 已声明非真沙箱 | README 增加「安全模型」章节：默认无审批、非沙箱、推荐装配（`WithReadOnlyMode` + 审批）；quickstart 补只读示例 |
| R-8 | P2 | pending | 存储边界文档化 | `FileStore` 依赖 `flock` 与 `fsync(dir)`（`session/store.go:169-246`），NFS / 共享卷上不保证；无 DB 版 Store 参考实现 | Store 注释与 README 标注部署边界；列出 DB Store 必须满足的语义（revision 单调、同内容幂等、校验和） |
| R-9 | P2 | pending | 工程化基线 | 无 CI 配置；仅有 tag（v0.9.8），无 CHANGELOG；无覆盖率门槛 | CI 跑 `gofmt -l` / `go vet` / `go test -race`；CHANGELOG 覆盖 v0.9.8；记录关键包覆盖率基线 |
| R-10 | P2 | done | 引擎边界的设计决策记录（ADR） | 对照实现（内部 ADK 仓）的消费方实证：顶层 `Runnable` 0 处使用、`Agent` 仅在构造函数返回值出现 1 次，且因 `Agent` 缺 `Close` 只能把释放函数旁挂在返回值上；Rei 用具体 `*agents.AgentLoop` 但没有文字记录取舍 | 已落地：[design/contract-first-adk.md §6](design/contract-first-adk.md) 记录「单实现不引入引擎接口」与重新评估条件；README「扩展点」表已加指引 |
| R-11 | P1 | pending | 事件投递的可选隔离边界（有界 + 丢弃 + 计数），默认仍同步 | `EventHandler` 在运行 goroutine 上同步调用（`events/events.go:65-66`、`session/session.go:211`）；宿主 handler 一慢（如 SSE 客户端卡住），模型流读取被直接拖住，只能等首字节 / 停滞看门狗或 ctx 取消 | 新增可选适配器（`events.BufferedHandler` 或 `session.WithEventBuffer`）：数据帧可丢 / 可合并、控制帧零丢失、丢弃数可读；默认路径与现有测试完全不变 |
| R-12 | P1 | pending | 契约一致性测试套件（`contracttest/`）与 fake 入库 | 9 个契约零 conformance；`FileStore` 的 revision / 幂等语义、`Tool` 的 panic / 超时语义、`Compressor` 的失败语义都只写在实现与注释里 | 每个行为型契约一个 suite（Provider / Store / Compressor / Tool / Approver / Transport），只依赖公开 API；每个契约至少一个 fake；宿主实现可直接挂载 |
| R-13 | P2 | pending | 契约版本与兼容策略落地 | 事件是封闭集合（28 种），但无 CHANGELOG 契约小节、无弃用流程；`events_test.go` 未做「0 缺失 / 0 多余」双向断言 | CHANGELOG 增「契约变更」小节；事件集合快照双向断言；契约六段说明纳入 PR 清单 |

## 细节说明

### R-1 截断终态

- 现状：`agents/loop.go:367` 在 `finish == "length"` 且续写次数未用尽时插入「继续写」提示；续写用尽后直接落到 `finish = core.FinishStop`（`agents/loop.go:374`）。`core/usage.go:42-46` 只有 `stop / max_iterations / max_cost / abort / error`。
- 影响：宿主会把「被 token 上限截断的半截答案」当成自然结束，前端不会提示回答不完整。
- 做法：新增 `core.FinishTruncated`；续写用尽且上游仍为 `length` 时使用它，`AgentEnd.FinishReason` 原样带出。
- 验收：`WithMaxContinuations(0)` + provider 返回 `length` → truncated；默认 2 次续写后仍 `length` → truncated；自然 `stop` 不受影响。
- 完成（2026-12-29）：新增 `core.FinishTruncated = "truncated"`；`agents/loop.go` 在 `finish=length` 且续写耗尽后返回 `truncated`，自然 `stop` 保持不变。验证：`go test ./core ./agents`、`go test -race ./...` 全绿。

### R-2 最小日志

- 现状：仓库没有任何日志设施，全部可观测性依赖事件；但后台任务投递、关闭阶段、MCP 冷却命中都可能没有事件消费方在场。
- 影响：这类失败只返回给「可能已经不存在的调用方」，排障只能靠复现。
- 做法：新增公开 `logx.Logger` 接口（`*slog.Logger` 天然满足）与 `logx.NewWriter(w, FormatFunc)` 自定义格式实现，默认 `logx.Nop()`；`session.WithLogger`、`mcp.WithLogger`、`rei.WithLogger` 注入；只在兜底与降级路径记录，不替换事件。
- 验收：注入 logger 后，MCP 连接失败、持久化失败、后台任务投递失败各有一条日志；不注入时零输出，事件契约与现有测试不变。
- 完成（2026-12-29）：新增 `logx.Logger`、`Record`/`Attr`/`Level`、`FormatFunc`、`NewWriter`、`DefaultFormat`、`Nop`/`OrNop`；`session.WithLogger`、`mcp.WithLogger`、`rei.WithLogger` 支持可选 `logx.Logger`，默认使用 `slog.DiscardHandler`。持久化失败记 Error；后台任务结果未投递/输入队列满丢弃、MCP 连接失败与冷却命中记 Warn；事件契约与默认静默行为不变。验证：`go test ./...`、`go test -race ./...`、`go vet ./...`、`gofmt -l .`。

### R-3 非流式降级

- 现状：`AgentLoop.streamOnce` 只调用 `provider.Stream`；`provider.Complete` 独立存在但只被压缩复用。
- 影响：只提供非流式 `/chat/completions` 或 SSE 被中间网关截断的环境无法使用。
- 做法：`agents.WithNonStreaming()`；非流式时把整段正文作为单条 `content_chunk` 发出，`llm_start/llm_end` 与工具流程保持一致。
- 验收：fake provider 在非流式模式下完成一次含工具调用的运行；事件顺序与流式版本一致（正文帧数除外）。

### R-4 轮次聚合

- 现状：一次运行后宿主只能拿到 error 或自己监听事件；`RunResult.Messages` 留在 Session，未向外提供轮次视图。
- 影响：Web 宿主需要重复实现「把增量事件拼成本轮消息」的逻辑，且容易在工具调用与压缩轮次上拼错。
- 做法：新增 `session.Round`（或 `events.RoundEnd` 事件）携带本轮消息、终止原因、摘要索引；不改变既有事件类型。
- 验收：含 2 个工具调用的运行可拿到 `[user, assistant(tool_calls), tool, tool, assistant]`；压缩轮摘要索引为真实位置，无压缩为 -1。

### R-5 用户命令

- 现状：没有 Command 概念；`/summary` 这类「用户指令」只能由宿主在 `Run` 之前自行处理后塞 user 消息。
- 影响：产品侧每条命令都要在宿主里重写一遍，且无法统一阻断/上报。
- 做法：`session.Command` 接口（`Name() / Do(ctx, *Session) (result string, blocked bool, err error)`）+ `WithCommands()`；在取 inbox 之后、`RunStream` 之前执行，结果发命令事件。
- 验收：注册一个 `/summary` 命令后，触发时不进入模型调用，宿主收到命令结果事件；命令失败只告警、不阻断。

### R-6 长期记忆

- 现状：系统提示 = 基础契约 + project instructions + 宿主 extra；没有 LTM 概念，宿主只能把记忆塞进 extra。
- 影响：记忆与提示词混在一起，无法单独测试位置，也无法在压缩时保留。
- 做法：`agents.WithLongTermMemory(text)`，固定拼在基础系统提示之后、历史消息之前。
- 验收：单测断言请求的字节顺序为 system → LTM → 历史 → 本轮 user；LTM 不写回历史、不参与压缩。

### R-10 引擎边界的设计决策

- 背景：对照实现（内部 ADK 仓）的真实消费方里，顶层 `Runnable` 接口 0 处使用、`Agent` 接口只在构造函数返回值出现 1 次；同一份代码还因为 `Agent` 没有 `Close`，把 MCP 资源释放函数旁挂在构造函数返回值上。证据说明「顶层接口 + 通道返回」没有换来可替换性，只把复杂度推给了消费方。
- 现状：Rei 用具体 `*agents.AgentLoop`，在当前定位下是正确取舍，但仓内没有文字解释；后续贡献者容易照搬「接口先行」再加一层空接口。
- 做法：新增 ADR，固定三条：① 单实现不引入顶层接口；② 接口只放在真变化点（Provider / Tool / Compressor / Store / Approver）；③ 若未来要支持多引擎，签名必须是 `Run(ctx, RunRequest, Handler) (*RunResult, error)` 且带生命周期方法（`Close` / `Abort`），禁止 channel-only。
- 验收：已由 [design/contract-first-adk.md §6](design/contract-first-adk.md) 落地；README「扩展点」表已加指引。**状态：done（2026-10-27）**。

### R-11 事件投递的隔离边界

- 背景：对照实现（内部 ADK 仓）用 512 帧有界缓冲把内核与外部消息处理解耦，**意图正确**；但它的通道只有「有界阻塞」与「无界静默」两种模式，满时阻塞落在读模型流的协程上，最终把「客户端慢」放大成「模型调用超时」。结论：**缓冲要真正兑现隔离，必须是「有界 + 丢弃」**，而不是「有界 + 阻塞」。
- 现状：Rei 的 `EventHandler` 同步调用，零队列、顺序确定、取消同步；代价是宿主必须自己保证非阻塞——SSE 客户端一卡，`streamOnce` 的读循环就被拖住，只能靠 `firstChunk` / `stallTimeout` 或 ctx 取消兜底，而这些兜底会把「客户端慢」报成「模型失败」。
- 方案（**opt-in，不改变默认契约**）：
  1. 数据帧（`content_chunk` / `reasoning_chunk`）：有界队列 + 丢最旧（或 30–50ms 合并窗口），写满只覆盖、绝不阻塞运行；
  2. 控制帧（`agent_end` / `llm_error` / `tool_run_end` / 审批与提问 / `compress_*` / `task_*` / `plan_*`）：可靠投递，必要时阻塞（频率低、数量少）；
  3. 暴露队列深度与丢弃计数（新增 `Stats` 或事件），让「客户端太慢」可观测，而不是表现为超时。
- 验收：慢消费者压测下 `RunStream` 不被阻塞、模型流持续读取；控制帧零丢失；丢弃计数准确；`go test -race` 干净；未启用适配器时行为与现有测试完全一致。
- 不做：内核默认不引入 channel（Rei 的定位是内核，「同步 + 宿主自管」仍是首选默认）；`events.Event` 契约不改成「可丢弃」——只有适配器内部丢，事件本身仍按可靠语义定义。

### R-12 契约一致性测试

- 现状：9 个契约（Provider / Stream / Tool / ToolTimeout / Compressor / Store / Transport / Approver / Asker / ApprovalPolicy）没有任何共享测试；语义只散落在实现注释里（如 `FileStore` 的 revision 单调、`ToolTimeout` 的负值含义）。
- 做法：新增 `contracttest/` 包，每个行为型契约一个 suite 函数（`func Provider(t *testing.T, p provider.Provider)` 形态），只依赖公开 API 与标准库，禁止 import 具体实现包；每个契约至少一个 fake 入库。
- 覆盖：正常路径、错误路径、ctx 取消、幂等（Store/Stream.Close）、并发（Tool/Approver）；`events.Event` 用集合快照替代。
- 验收：`go test ./contracttest/...` 全绿；`FileStore`、`MemoryStore`、三个 provider、`tools.Engine` 的内置工具、`Session` 的审批器全部挂上 suite；宿主实现可按 README 指引接入。
- 依据：[design/contract-first-adk.md §5](design/contract-first-adk.md)。

### R-13 契约版本与兼容策略

- 现状：事件是封闭集合（28 种），但 `events_test.go` 只校验名字稳定，没有「0 缺失 / 0 多余」的集合断言；无 CHANGELOG 的契约变更小节，也没有弃用流程。
- 做法：① 事件集合快照双向断言（新增/删除都必须显式改快照）；② CHANGELOG 增加「契约变更」小节，破坏性变更单列；③ 契约演进规则：优先新增可选小接口（如 `ToolTimeout` 模式），必须改时走「新接口 + 旧接口 Deprecated + 一个 minor 周期」。
- 验收：事件集合断言在 CI 中运行；CHANGELOG 有契约小节并覆盖当期 tag；契约六段说明纳入 PR 评审清单。
- 依据：[design/contract-first-adk.md §7](design/contract-first-adk.md)。

## 明确不跟进 ADK 的部分

- **不引入接口层**：ADK 有 34 个接口，把 CheckPoint / Compressor / Assembler 全部外置给 Web 层；而其真实消费方里，顶层 `Agent` / `Runnable` 的使用点只有 1 处（`Runnable` 为 0），收益集中在 `Tool`（12 个实现文件）/ `Command`（4 个）/ `CheckPoint`（2 个）这些协作方契约上。Rei 的定位是开箱可用的内核：只保留 9 个承重契约（见 [design/contract-first-adk.md §4](design/contract-first-adk.md)），不为单实现造抽象。
- **不复刻产品协议**：`query_start / query_end / Conversation` 是 ADK 的 Web 契约，Rei 用事件 + trace 投影已能还原，不新增同义结构。
- **不跟随单厂商 Provider**：ADK 的路径与鉴权硬编码，Rei 已支持 OpenAI 兼容 / Anthropic / Responses 三种协议。

反过来，本清单的 R-1 / R-4 / R-5 / R-6 / R-10 / R-11 / R-12 / R-13 正是从 ADK 的设计里挑出来的、与 Rei 现有能力不冲突且能独立验证的补强项。

## 维护方式

- 完成一项即更新状态列，必要时在下方补一行「完成说明 + 验证命令」。
- 新增项按 R-14、R-15 递增，不要复用已关闭编号。
- 取消项保留记录并写明原因，不直接删除。
