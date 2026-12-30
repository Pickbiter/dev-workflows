# dev-workflows

**把需求讨论、交互设计、开发、审查和测试带到 Codex、Claude Code 与 Cursor。** 一次用户级安装，跨项目使用。你可以只调用其中一项，也可以从团队已确认的 PRD、设计稿或接口契约直接开始开发。

[下载 v0.1.4](https://github.com/Pickbiter/dev-workflows/releases/tag/v0.1.4) · [安装与升级](docs/quickstart.md) · [使用示例](docs/usage.md) · [English](README.en.md) · [MIT](LICENSE)

## 从你手上的材料开始

| 你现在有什么 | 可以直接这样说 | 预期交付 |
|---|---|---|
| 一个还没定下来的想法 | 讨论一下采购单退回后怎么重提。先明确谁能操作，今天只讨论。 | 需求边界、待确认的问题和验收条件 |
| 已经确认的需求 | 设计移动端退回重提的交互，沿用现有视觉，补齐弱网和失败状态。 | 操作路径、界面状态和异常恢复 |
| 已定稿的工单和 UI | 按工单和设计稿直接开发，补单测、本地自测，再给提测说明。 | 实现、测试证据和未覆盖范围 |
| 只有后台服务接口 | 只为重试和幂等写测试用例，先别执行。 | 请求样例、预期结果和执行前提 |

适用于 Web、移动应用、桌面客户端和后台服务。技能随命令行程序分发，无需把工具源码放进业务仓库。

## 快速安装

**1. 下载并解压。** 选择系统和处理器对应的 ZIP，用 [SHA256SUMS](https://github.com/Pickbiter/dev-workflows/releases/download/v0.1.4/SHA256SUMS) 核对文件。预编译包无需 Go 或 Python。

| 系统 | ARM64 | AMD64 / x86-64 |
|---|---|---|
| macOS | [Apple 芯片](https://github.com/Pickbiter/dev-workflows/releases/download/v0.1.4/dev-workflows-0.1.4-darwin-arm64.zip) | [Intel](https://github.com/Pickbiter/dev-workflows/releases/download/v0.1.4/dev-workflows-0.1.4-darwin-amd64.zip) |
| Windows | [Arm](https://github.com/Pickbiter/dev-workflows/releases/download/v0.1.4/dev-workflows-0.1.4-windows-arm64.zip) | [Intel / AMD](https://github.com/Pickbiter/dev-workflows/releases/download/v0.1.4/dev-workflows-0.1.4-windows-amd64.zip) |
| Linux | [ARM64](https://github.com/Pickbiter/dev-workflows/releases/download/v0.1.4/dev-workflows-0.1.4-linux-arm64.zip) | [x86-64](https://github.com/Pickbiter/dev-workflows/releases/download/v0.1.4/dev-workflows-0.1.4-linux-amd64.zip) |

**2. 打开安装向导。** 已安装 0.1.0 至 0.1.3 的用户请先看[升级步骤](docs/quickstart.md#升级已有安装)。首次安装从解压目录打开向导。

| 系统 | 启动方式 | 终端命令 |
|---|---|---|
| macOS | 双击 `安装工作流.command` | `./dev-workflows setup` |
| Windows | 双击 `dev-workflows.exe` | `.\dev-workflows.exe setup` |
| Linux | 在解压目录打开终端 | `./dev-workflows setup` |

**3. 看清勾选项，再输入 `y`。** 默认勾选检测到的客户端和全部 12 项技能。漏掉客户端可输入 `t all` 手动全选，或用 `t 1,3` 只选 Codex 和 Cursor。输入 `d` 看具体文件，直接回车取消。确认后自动安装并逐个复核，选全包时每个目标应显示 `12/12`。仅有配置目录也可能被检测到，请核对是否仍在使用该客户端。

完成后直接在客户端打开新会话。**使用技能无需设置 PATH**。如果终端找不到管理命令，请用安装结果给出的完整路径，或查看[命令查找说明](docs/quickstart.md#管理器与命令查找)。安装包未签名或公证，系统拦截时请遵循设备策略。

## 第一次使用

Cursor 请先重载窗口。进入新会话后，可以先试一个不需要访问仓库的请求。

> 根据下面的信息，100 字以内汇总进度和阻塞，只用本条消息。登录接口已完成，单元测试 18 项通过，短信服务测试账号还没到。

期望回答会区分已完成事项和阻塞，不需要查询项目或重新跑测试。想明确指定技能时，使用客户端自己的入口。

| 客户端 | 显式调用 |
|---|---|
| Codex | 输入 `$report-progress`，或用 `/skills` 查找 |
| Claude Code | 输入 `/report-progress` |
| Cursor | 在 Agent 对话中输入 `/`，搜索 `report-progress` |

`doctor` 核对安装文件和登记。自然语言能否选中预期技能取决于客户端、模型和上下文。请以实际加载的技能、工具调用记录和结果为准。

## 按需选装

向导中输入 `p 4,5` 可选工程和质量包。脚本调用 `install` 默认只安装 `core`。选择其他包时自动带上 `core`。可重复使用 `--pack`，例如 `--pack engineering --pack quality`，合计安装 9 项技能。

| 能力包 | 技能 |
|---|---|
| `core` · 选择与协作 | [选择工作流](skills/select-workflow/SKILL.md) · [评估项目](skills/assess-project/SKILL.md) · [检查开工条件](skills/check-development-readiness/SKILL.md) · [报告进度](skills/report-progress/SKILL.md) |
| `product` · 产品 | [讨论需求](skills/discuss-requirements/SKILL.md) |
| `design` · 设计 | [设计交互](skills/design-interactions/SKILL.md) · [设计用户界面](skills/design-user-interfaces/SKILL.md) |
| `engineering` · 工程 | [制定实施计划](skills/plan-implementation/SKILL.md) · [开发功能](skills/implement-feature/SKILL.md) · [审查代码](skills/review-code/SKILL.md) |
| `quality` · 质量 | [编写测试用例](skills/write-test-cases/SKILL.md) · [运行测试](skills/run-tests/SKILL.md) |

[使用指南](docs/usage.md)提供每项技能的自然语言示例。安装包已包含[工单 248](examples/request-248/README.md)和独立验收脚本，可离线练习从产品和设计交接直接进入开发。

## 配置和版本管理

- 新客户端默认尝试启用[统一协作约定](docs/session-guidance.md)。仅在能安全新增时写入，已有同名说明会保留。只想装技能可加 `--guidance off`。
- 管理器只写用户级目录，不修改业务项目或已有的个人设置。默认不创建终端启动文件。安装后主动调用开发类技能时，客户端仍可在授权范围内修改项目。
- 先装 Cursor 再加装其他客户端时，原副本保留。可用 `./dev-workflows optimize --dry-run` 查看[整理与回滚](docs/quickstart.md#整理-cursor-独立副本)。
- 已登记的文件被手改时，管理器会报告冲突。写入命令都支持 `--dry-run`。管理器提供本地升级、单次回滚、中断恢复和卸载，详见[安装指南](docs/quickstart.md)。
- 当前版本不提供项目级安装、联网自动更新或子代理编排。Cursor 规则的实际加载需在本机复核。Windows 已完成交叉编译和归档校验，尚未实机验收。

## 从源码构建

需要 Git 和 Go 1.25 或更高版本。首次构建需下载 `go.mod` 中锁定的依赖。

```sh
git clone https://github.com/Pickbiter/dev-workflows.git
cd dev-workflows
go mod download
go build -trimpath -buildvcs=false -o bin/ ./cmd/dev-workflows
./bin/dev-workflows list
./bin/dev-workflows setup
```

在向导里核对安装范围。Windows 使用 `.\bin\dev-workflows.exe setup`。

[命令参考](docs/cli.md) · [贡献指南](CONTRIBUTING.md) · [测试与验收记录](docs/acceptance.md) · [变更记录](CHANGELOG.md) · [反馈问题](https://github.com/Pickbiter/dev-workflows/issues)

项目采用 [MIT 许可证](LICENSE)。第三方组件保留各自的许可与版权声明。
