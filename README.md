# dev-workflows

**把需求讨论、交互设计、开发、审查和测试带到 Codex、Claude Code 与 Cursor。** 一次用户级安装，跨项目使用。你可以只调用其中一项，也可以从团队已确认的 PRD、设计稿或接口契约直接开始开发。

[下载 v0.1.8](https://github.com/Pickbiter/dev-workflows/releases/tag/v0.1.8) · [安装与升级](docs/quickstart.md) · [使用示例](docs/usage.md) · [English](README.en.md) · [MIT](LICENSE)

## 从你手上的材料开始

| 你现在有什么 | 可以直接这样说 | 预期交付 |
|---|---|---|
| 一个还没定下来的想法 | 讨论一下采购单退回后怎么重提。先明确谁能操作，今天只讨论。 | 需求边界、待确认的问题和验收条件 |
| 已经确认的需求 | 设计移动端退回重提的交互，沿用现有视觉，补齐弱网和失败状态。 | 操作路径、界面状态和异常恢复 |
| 已定稿的工单和 UI | 按工单和设计稿直接开发，补单测、本地自测，再给提测说明。 | 实现、测试证据和未覆盖范围 |
| 只有后台服务接口 | 只为重试和幂等写测试用例，先别执行。 | 请求样例、预期结果和执行前提 |

适用于 Web、移动应用、桌面客户端和后台服务。技能随命令行程序分发，无需把工具源码放进业务仓库。

## 快速安装

**1. 下载对应的 ZIP 和校验文件。** 按[系统和处理器选择一条校验命令](docs/quickstart.md#下载和校验)，用 [SHA256SUMS](https://github.com/Pickbiter/dev-workflows/releases/download/v0.1.8/SHA256SUMS) 自动比对，看到 `OK` 后完整解压。预编译包无需 Go 或 Python。

| 系统 | ARM64 | AMD64 / x86-64 |
|---|---|---|
| macOS | [Apple 芯片](https://github.com/Pickbiter/dev-workflows/releases/download/v0.1.8/dev-workflows-0.1.8-darwin-arm64.zip) | [Intel](https://github.com/Pickbiter/dev-workflows/releases/download/v0.1.8/dev-workflows-0.1.8-darwin-amd64.zip) |
| Windows | [Arm](https://github.com/Pickbiter/dev-workflows/releases/download/v0.1.8/dev-workflows-0.1.8-windows-arm64.zip) | [Intel / AMD](https://github.com/Pickbiter/dev-workflows/releases/download/v0.1.8/dev-workflows-0.1.8-windows-amd64.zip) |
| Linux | [ARM64](https://github.com/Pickbiter/dev-workflows/releases/download/v0.1.8/dev-workflows-0.1.8-linux-arm64.zip) | [x86-64](https://github.com/Pickbiter/dev-workflows/releases/download/v0.1.8/dev-workflows-0.1.8-linux-amd64.zip) |

**2. 进入与 ZIP 同名的文件夹，在能看到安装脚本的目录打开终端。** 只执行与你的终端匹配的那一条。已有 0.1.0 至 0.1.7 的用户请先看[升级步骤](docs/quickstart.md#升级已有安装)。

**Zsh**（macOS 常用）

```zsh
source ./setup.zsh
```

**Bash**（Linux 常用）

```bash
source ./setup.bash
```

**Windows PowerShell**（保留开头的点和空格）

```powershell
. .\setup.ps1
```

也可双击 macOS 的 `安装工作流.command` 或 Windows 的 `dev-workflows.exe`，安装后按提示打开临时终端。只运行程序可用 `./dev-workflows setup` 或 `.\dev-workflows.exe setup`，再按安装结果启用当前终端。

**3. 核对范围，输入 `y` 安装。** 默认勾选找到本地程序的客户端和全部 12 项技能。只有配置目录时需手动选。`t 1,3` 选择 Codex 和 Cursor，`t 2` 选择 Claude Code，`t all` 手动全选。`d` 看文件明细，直接回车取消。若有自定义配置目录，按提示选择 `l custom` 或 `l standard`。

首次安装建议保留 **`c 1` 推荐安装**。向导检查已有的个人命令目录，同时列出可安全新增的启动文件。Linux 可能提供用户服务入口，Windows 可能提示追加用户 PATH。请核对清单后再确认。`c 2` 仅临时启用，`c 3` 仅安装管理器和所选技能。需要独立启动编辑器时，可选 `i vscode`、`i cursor` 或 `i all`。

**如提示已有同名命令，跳过下面的短命令。** 继续用原程序。检查本工作流时，macOS 和 Linux 用 `"$HOME/.dev-workflows/manager/dev-workflows" doctor`，Windows PowerShell 用 `& "$HOME\.dev-workflows\manager\dev-workflows.exe" doctor`。技能可直接在客户端使用。

**4. 切换到任意目录验证。** 首行应显示 `dev-workflows 0.1.8`。

```sh
dev-workflows version
```

再检查各客户端，全包应分别显示 `12/12`。

```sh
dev-workflows doctor
```

用完整路径运行 `doctor` 能确认安装文件，短命令还需要当前环境能找到程序。需要在新终端、脚本或 IDE 任务中直接运行命令时，**在实际使用的环境里**再执行一次。看到“独立子进程 · 通过”，说明该环境能找到并运行已安装的命令。

```sh
dev-workflows doctor --check-command
```

- **新终端**　新开窗口再测。推荐模式可在 PATH 已包含的安全个人目录 `~/.local/bin` 和 `~/bin` 放置转发入口。不会创建这两个目录，不会改写已有启动文件。
- **独立脚本**　在实际的脚本运行环境验证。若该进程找不到命令，可用[私有管理器的 `exec --`](docs/usage.md#独立脚本和-ide-缺少命令目录时) 单独启动任务。
- **IDE**　[分别核对集成终端和进程任务](docs/usage.md#在终端脚本和-ide-中验证命令)。例如在进程任务运行 `dev-workflows doctor --check-command --environment ide`。若选装了 IDE 启动脚本，请完全退出编辑器，再从 `~/.dev-workflows/launchers/` 启动。
- **技能使用独立于命令行。** 安装包未经开发者证书签名或公证，系统拦截时请遵循设备策略。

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

向导中输入 `p 4,5` 可选工程和质量包。脚本调用 `install` 默认只安装 `core`。选择其他包时自动带上 `core`。可重复使用 `--pack`，例如 `--pack engineering --pack quality`，合计安装 9 项技能。已装全包后改选 9 项，结果会显示本次复核 `9/9`、保留未选 3、已登记总计 12。

| 能力包 | 技能 |
|---|---|
| `core` · 选择与协作 | [选择工作流](skills/select-workflow/SKILL.md) · [评估项目](skills/assess-project/SKILL.md) · [检查开工条件](skills/check-development-readiness/SKILL.md) · [报告进度](skills/report-progress/SKILL.md) |
| `product` · 产品 | [讨论需求](skills/discuss-requirements/SKILL.md) |
| `design` · 设计 | [设计交互](skills/design-interactions/SKILL.md) · [设计用户界面](skills/design-user-interfaces/SKILL.md) |
| `engineering` · 工程 | [制定实施计划](skills/plan-implementation/SKILL.md) · [开发功能](skills/implement-feature/SKILL.md) · [审查代码](skills/review-code/SKILL.md) |
| `quality` · 质量 | [编写测试用例](skills/write-test-cases/SKILL.md) · [运行测试](skills/run-tests/SKILL.md) |

[使用指南](docs/usage.md)提供每项技能的自然语言示例。安装包已包含[工单 248](examples/request-248/README.md)和独立验收脚本，可离线练习从产品和设计交接直接进入开发。

## 配置和版本管理

- 新客户端默认尝试启用[统一协作约定](docs/session-guidance.md)。仅在能安全新增时写入，已有同名说明会保留。只想装技能可用 `g keep` 保留已有约定且不新增。`g off` 会停用并移除未改动的托管约定。
- 旧版升级时，已核验且无冲突的原管理器路径会保留为兼容入口。遇到冲突请先看[迁移说明](docs/quickstart.md#升级已有安装)。
- 管理器只管理当前用户的安装，不改写已有启动文件、IDE 设置或业务项目。新装向导会列出持久化变更，升级默认保留原选择。安装后主动调用开发类技能时，客户端仍可在授权范围内修改项目。
- 先装 Cursor 再加装其他客户端时，原副本保留。可用 `./dev-workflows optimize --dry-run` 查看[整理与回滚](docs/quickstart.md#整理-cursor-独立副本)。
- 已登记的文件被手改时，管理器会报告冲突。写入命令都支持 `--dry-run`。在交互终端先看变更，再输入 `y` 确认。`--yes` 会免确认写入。管理器提供本地升级、单次回滚、中断恢复和卸载，详见[安装指南](docs/quickstart.md)。
- 当前版本不提供项目级安装、联网自动更新或子代理编排。Cursor 规则的实际加载需在本机复核。Windows 已完成交叉编译和归档校验，尚未实机验收。

## 从源码构建

需要 Git 和 Go 1.25 或更高版本。首次构建需下载 `go.mod` 中锁定的依赖。

```sh
git clone https://github.com/Pickbiter/dev-workflows.git
cd dev-workflows
go mod download
go build -trimpath -buildvcs=false -o bin/ ./cmd/dev-workflows
./bin/dev-workflows list
```

构建完成后用 `./bin/dev-workflows setup` 打开向导。Windows 使用 `.\bin\dev-workflows.exe setup`。

[命令参考](docs/cli.md) · [贡献指南](CONTRIBUTING.md) · [测试与验收记录](docs/acceptance.md) · [变更记录](CHANGELOG.md) · [反馈问题](https://github.com/Pickbiter/dev-workflows/issues)

项目采用 [MIT 许可证](LICENSE)。第三方组件保留各自的许可与版权声明。
