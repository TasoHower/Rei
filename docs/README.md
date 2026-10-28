# Rei 文档索引

- 仓库主页、快速开始、能力清单：[../README.md](../README.md)
- 待办清单：[TODO.md](TODO.md)
- 设计文档：
  - [契约化演进设计（Contract-first ADK）](design/contract-first-adk.md)：契约判据、六段规范、契约清单与缺口、contracttest、引擎边界 ADR、版本兼容、演进阶段

## 规划中

以下文档尚未落地，列入待办或按需补充：

| 文档 | 内容 | 关联 |
|---|---|---|
| `design/events.md` | 28 种事件的契约手册：类型、字段、顺序、失败语义 | R-13 / 事件集合断言 |
| `design/security.md` | 安全模型：审批默认值、只读模式、bash 护栏边界、路径 containment | R-7 |
| `design/stores.md` | 持久化后端：FileStore 部署边界、DB 版 Store 的语义要求 | R-8 |

## 约定

- 文档语言：中文；代码、接口名、事件名保留英文原文。
- 设计文档放 `docs/design/`，用 kebab-case 主题名命名（如 `contract-first-adk.md`）；待办统一收敛到 `docs/TODO.md`。
- 代码是事实来源：文档与实现冲突时，先核对代码，再改文档或改代码，不允许两边各说各话。
