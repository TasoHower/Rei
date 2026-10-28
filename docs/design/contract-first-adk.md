# Rei 契约化演进设计（Contract-first ADK）

- 状态：草案（2026-10-27）
- 适用：Rei 内核的 9 个扩展点（`events` / `provider` / `tools` / `compress` / `session.Store` / `mcp.Transport` / `Approver` / `Asker` / `ApprovalPolicy`）
- 关联待办：[../TODO.md](../TODO.md)
- 一句话：把「接口」升级为「契约」——每个扩展点都要有明确语义、错误分类、并发模型、生命周期、兼容策略和一致性测试，而不只是一个方法签名。

## 1. 判据：什么才算「严谨的契约」

四条硬判据，缺一不可：

| # | 判据 | 含义 | 不满足的后果 |
|---|---|---|---|
| 1 | **承重** | 有真实消费方；实现 ≥1、测试 fake ≥1；零引用的接口视为文档缺陷 | 抽象变成注释，改与不改都无人感知 |
| 2 | **闭合** | 调用方所需的结果、错误、生命周期都在契约里 | 实现靠类型断言或旁挂返回值补齐，契约名存实亡 |
| 3 | **可测** | 提供 conformance suite，任何实现挂上即验证；fake 入库 | 契约无法被证伪，实现各自漂移 |
| 4 | **兼容可控** | 破坏性变更走显式流程；扩展优先新增可选接口 | 一次改动横跨所有宿主，升级即破坏 |

对照实现（内部 ADK）及其唯一消费方的三个反例，恰好各踩一条：

- 顶层 `Runnable → Agent` 是空派生、`Runnable` 零引用 —— **不承重**；
- 契约只返回事件通道，消费方必须从事件流重建消息 —— **不闭合**；
- `Agent` 没有 `Close`，消费方只能把释放函数旁挂在构造函数返回值上 —— **不闭合**。

结论：问题不在「抽象太多」，而在「契约没闭合」。Rei 的演进目标是补齐这四条，而不是减少或增加接口数量。

## 2. 分层与依赖方向

```
宿主（HTTP / CLI / UI / 机器人）
  └─ session            长时容器：输入队列 / 历史 / 审批 / 持久化
      └─ agents         运行引擎：ReAct / 重试 / 压缩 / 预算 / 护栏
          ├─ tools      工具协议 + 执行引擎
          ├─ provider   模型接入（OpenAI 兼容 / Anthropic / Responses）
          ├─ compress   压缩策略
          └─ events     事件契约（唯一的对外可观测面）
              └─ core   零依赖共享类型：消息 / 工具调用 / 用量 / 成本
```

约束：

- 依赖必须单向；`core` 不依赖任何包，`events` 只依赖 `core`。
- 契约包不得反向依赖实现包（否则替换实现就是循环）。
- 新增 `contracttest/` 只被 `_test.go` 引用，不进入运行时依赖图。
- 顶层引擎保持具体类型，见 §6。

## 3. 契约规范：每个契约必须写清六件事

包注释或接口注释缺任意一段，视为契约未完成：

| # | 段落 | 必须回答的问题 |
|---|---|---|
| 1 | 语义 | 做什么、不做什么、与相邻契约的边界在哪 |
| 2 | 错误 | 哪些错误可重试、哪些是终态、是否带分类与重试提示 |
| 3 | 并发 | 可否并发调用、是否阻塞、是否必须 honor `ctx`、超时归属 |
| 4 | 所有权 | 谁创建、谁关闭、关闭是否幂等、关闭后调用如何表现 |
| 5 | 结果 | 结果与行为分离；禁止只交付 channel 或裸字符串 |
| 6 | 兼容 | 破坏性变更如何演进（新增可选接口 / 新版本接口 / 弃用周期） |

写法约定：

- 行为接口用动词（`Compress`、`Save`、`Approve`），不叫 `Manager`、`Handler` 这类泛化名。
- 可选能力用独立小接口（如 `tools.ToolTimeout`），实现方按需满足；**禁止**把可选能力塞进主契约。
- 结果用结构体（`tools.Result`、`agents.RunResult`、`session.Snapshot`），不用多返回值堆砌。
- 契约内不得出现 `interface{}` / `any` 作为数据载体（`Result.Metadata` 这类宿主透传字段除外，且必须有命名空间约定）。

## 4. 契约清单与现状缺口

| 契约 | 现有实现 | 语义缺口 | 目标状态 |
|---|---|---|---|
| `provider.Provider` / `Stream` | OpenAI 兼容、Anthropic、Responses | 错误分类已定义（`provider.Kind`），但 `Stream.Close` 幂等、`Recv` 结束语义只在注释里 | 六段说明 + conformance（含 429 / 上下文超限 / 流中断） |
| `tools.Tool` | 8 个内置 + MCP 适配 | `CanParallel` 承载「只读」语义但未成文；超时覆写靠可选接口 | 明确只读=可并发的判定表 + conformance（panic / 超时 / 截断） |
| `tools.ToolTimeout` | `explore` 等 | 负值语义（不设超时）只在实现处说明 | 写进契约注释 + 单测 |
| `session.Store` | `FileStore`、`MemoryStore` | revision 单调、同内容幂等、冷启动、校验和等语义只散落在 `FileStore` 注释 | 提升为 `Store` 契约文档 + conformance |
| `compress.Compressor` | `Trigger`、`LLM` | 「失败必须返回 error 且不得修改入参、由调用方保留原上下文」未成文 | 写入契约 + 失败路径 fake |
| `events.Event` | 28 种封闭集合 | 事件名快照测试已有，但未断言「集合完整、无多余」 | 双向断言（0 缺失 / 0 多余） |
| `events.EventHandler` | 函数类型 | 「必须非阻塞」只在注释；无可靠/可丢分类 | R-11：帧分级 + 可选缓冲适配器 |
| `events.Approver` / `Asker` | `Session` 实现 FIFO | 队首语义、超时即拒绝、取消摘除写在实现里 | 提升为契约 + fake + conformance |
| `events.ApprovalPolicy` | `ReadOnlyPolicy` 等 | 谓词入参（只读标志）语义未成文 | 表驱动测试 + 文档 |
| `mcp.Transport` | stdio / http / sse | 握手顺序、错误透传、关闭幂等未成文 | 契约文档 + conformance |

共性缺口：**语义大量沉淀在实现里，契约包注释只覆盖了「做什么」，缺「错误 / 并发 / 所有权 / 兼容」四段；并且没有任何一致性测试。**

## 5. 契约测试（contracttest）

目录与形态：

```
contracttest/
├── provider.go     // func Provider(t *testing.T, p provider.Provider)
├── store.go        // func Store(t *testing.T, open func(*testing.T) session.Store)
├── compressor.go   // func Compressor(t *testing.T, c compress.Compressor)
├── tool.go         // func Tool(t *testing.T, tool tools.Tool)
├── approver.go     // func Approver(t *testing.T, a events.Approver)
└── transport.go    // func Transport(t *testing.T, tr mcp.Transport)
```

规则：

1. suite 只依赖公开 API 与标准库，**禁止** import 具体实现包（否则无法被宿主复用）。
2. 每个 suite 至少覆盖：正常路径、错误路径、取消/超时、幂等（如适用）、并发（如适用）。
3. 每个契约至少一个 fake 入库（`_test.go` 随仓库提交；Rei 的 `.gitignore` 不忽略测试）。
4. 宿主的实现可以直接挂 suite；这是 Rei 对「实现方」的验收手段，也是契约文档的可执行版本。
5. 覆盖判据：行为型契约 9 个 100% 有 suite；`events.Event` 用事件集合快照测试代替。

## 6. ADR：引擎边界——不引入 Runnable/Agent

- **背景**：对照实现把 `Runnable` 派生成 `Agent`、由 `Runner` 消费；但其真实消费方里 `Runnable` 0 引用、`Agent` 仅 1 处，且通道返回迫使消费方排空与重建消息。
- **决策**：Rei 顶层不引入引擎接口。`*agents.AgentLoop` 保持具体类型，`RunStream(ctx, RunRequest, handler) (*RunResult, error)`；`*session.Session` 同样保持具体类型。
- **理由**：单引擎 + 结果结构体已经提供强类型契约；接口只会把并发与错误语义藏进 channel，而 channel 是 Rei 明确避免的交付形态。
- **重新评估条件**（任一满足才考虑引入）：
  1. 出现第二套引擎（workflow / 多 agent 编排）且需要被 `Session` 无差别驱动；
  2. 出现跨仓发布需求，需要约束第三方实现；
  3. 宿主明确要求替换引擎实现。
- **若引入，必须满足**：`Run(ctx, RunRequest, Handler) (*RunResult, error)`；带 `Close()`；事件与结果分离；禁止 channel-only。

## 7. 版本与兼容

- **事件是封闭集合**：新增事件属于 minor；删除、改名、改字段语义属于 major；`events_test.go` 维护完整集合断言。
- **契约演进**：能新增可选小接口就不改既有方法；必须改时走「新接口 + 旧接口标记 Deprecated + 至少一个 minor 周期」。
- **版本**：semver + CHANGELOG（R-9）；CHANGELOG 必须有「契约变更」小节，单列破坏性项。
- **文档同步**：契约六段说明变更时同步更新，禁止只改代码（沿用仓库既有「落档留痕」要求）。

## 8. 演进阶段与待办映射

| 阶段 | 目标 | 对应待办 | 完成判据 |
|---|---|---|---|
| A 正确性闭合 | 运行终态与失败可表达 | R-1、R-2 | `-race` 全绿；截断、预算、取消、持久化失败均有用例 |
| B 契约闭合 | 结果、命令、记忆、事件边界、契约测试 | R-4、R-5、R-6、R-11、R-12 | 9 个契约 suite 全绿；fake 入库；R-11 适配器压测通过 |
| C 工程化 | CI、版本、兼容、边界文档 | R-9、R-13、R-7、R-8 | CI 绿；CHANGELOG 覆盖当期 tag；文档六段完整率 100% |
| 已决策 | 引擎边界 ADR | R-10（本文 §6） | — |

## 9. 度量与评审清单

| 指标 | 目标 |
|---|---|
| 承重契约比例 | 100%（零引用接口 0 个） |
| 契约六段说明完整率 | 100% |
| 行为型契约 conformance 覆盖 | 100% |
| 破坏性变更记录率 | 100% |
| 事件集合完整性 | 双向断言 0 缺失 / 0 多余 |

PR 评审清单：

- [ ] 新增/修改的契约具备六段说明
- [ ] 有 fake，并挂上对应 conformance suite
- [ ] 结果与行为分离，无 channel-only、无裸字符串结果
- [ ] 可选能力用独立小接口，未污染主契约
- [ ] 事件变更已更新集合快照与 CHANGELOG
- [ ] 没有为单实现造抽象；也没有把「实现里的事实」当成契约

## 10. 明确不做

- 不做 34 接口式的全量契约面：Rei 只需要 9 个承重契约。
- 不做「宿主补齐式」契约：`Compressor` / `Store` 由 Rei 提供默认实现，宿主可替换但不强制。
- 不为单实现引入顶层引擎接口（§6）。
- 不把 `events.Event` 改成可丢弃语义；丢弃只允许发生在 R-11 的可选适配器内部。
- 不把内部实现细节（file store 的 flock、MCP 的冷却）写成公共契约的一部分——它们是默认实现的行为，不是接口承诺。
