# dev-workflows 0.1.3 · 安装与升级指南

一次用户级安装可供多个项目使用。预编译包无需 Git、Go、Python 或管理员权限。先准备你要使用的本地客户端。管理器不会替你安装或登录 Codex、Claude Code 和 Cursor。

[全新安装](#全新安装) · [升级已有安装](#升级已有安装) · [找不到命令](#管理器与命令查找) · [回滚和卸载](#回滚中断恢复与卸载) · [使用示例](usage.md)

## 下载和校验

在 [v0.1.3 的 Assets](https://github.com/MichaelYao129/dev-workflows/releases/tag/v0.1.3) 下载对应的 `dev-workflows-0.1.3-系统-架构.zip` 和 [SHA256SUMS](https://github.com/MichaelYao129/dev-workflows/releases/download/v0.1.3/SHA256SUMS)。页面上的 `Source code` 是源码，需要自行编译。

| 系统 | 查看架构 | 文件名末尾 |
|---|---|---|
| macOS | 在“关于本机”查看芯片 | Apple 芯片用 `darwin-arm64.zip`，Intel 用 `darwin-amd64.zip` |
| Windows | 在“设置 → 系统 → 系统信息”查看系统类型 | 基于 x64 的处理器用 `windows-amd64.zip`，ARM64 用 `windows-arm64.zip` |
| Linux | 在终端运行 `uname -m` | `x86_64` 用 `linux-amd64.zip`，`aarch64` 或 `arm64` 用 `linux-arm64.zip` |

在下载目录算出 ZIP 的 SHA-256。将示例文件名替换成实际下载的文件名。

```sh
# macOS · Apple 芯片
shasum -a 256 dev-workflows-0.1.3-darwin-arm64.zip

# Linux · x86-64
sha256sum dev-workflows-0.1.3-linux-amd64.zip
```

```powershell
# Windows · x64
Get-FileHash .\dev-workflows-0.1.3-windows-amd64.zip -Algorithm SHA256
```

对照 `SHA256SUMS` 中同名文件的 64 位十六进制值，忽略大小写。不一致时请停止。核对通过后解压到自己的工具目录，保留整个解压目录以便以后升级或卸载。校验值用于检查下载内容是否一致。此版本未做开发者证书签名或公证。受管设备请遵循组织要求。

## 全新安装

在**解压目录**打开终端。已有安装请跳到[升级已有安装](#升级已有安装)。所有写入命令都支持 `--dry-run`，先核对工具、能力包和文件范围。`--tool all` 选择检测到的本地客户端，`--pack all` 安装全部 12 项技能。

**macOS 或 Linux** 先预览。

```sh
./dev-workflows list
./dev-workflows install --tool all --pack all --dry-run
```

确认预览后再安装。

```sh
./dev-workflows install --tool all --pack all
./dev-workflows doctor
```

**Windows PowerShell** 先预览。

```powershell
.\dev-workflows.exe install --tool all --pack all --dry-run
```

确认预览后再安装。

```powershell
.\dev-workflows.exe install --tool all --pack all
.\dev-workflows.exe doctor
```

下文的 `./dev-workflows` 在 PowerShell 中均换成 `.\dev-workflows.exe`。确认 `doctor` 没有报告缺失或冲突后，打开客户端新会话，按[使用指南](usage.md)验证首次调用。

### 按角色选装

**已有产品与 UI 团队的开发者**可以只给 Codex 加装工程和质量包。基础包随附，合计 9 项。

```sh
./dev-workflows install --tool codex --pack engineering --pack quality --dry-run
./dev-workflows install --tool codex --pack engineering --pack quality
./dev-workflows doctor --tool codex --pack engineering --pack quality
```

**产品与设计成员**可以在 Windows 为 Claude Code 和 Cursor 同时安装。需要单一客户端时删掉另一组 `--tool 名称`。

```powershell
.\dev-workflows.exe install --tool claude-code --tool cursor --pack product --pack design --dry-run
.\dev-workflows.exe install --tool claude-code --tool cursor --pack product --pack design
.\dev-workflows.exe doctor
```

不指定 `--pack` 时只安装 `core`。重复安装会复核文件，后加能力包会保留已有能力。技能或管理器名称冲突、已登记内容变化时整批停止。当前只支持用户级安装。

## 升级已有安装

在新版解压目录运行 `./dev-workflows version`，先确认正在使用目标版本。

从 0.1.0、0.1.1 或 0.1.2 升级时保留原安装，用新版程序直接升级。下面的命令同时启用统一协作约定。只想升级技能和安装管理器时，去掉两行中的 `--guidance auto`。

```sh
./dev-workflows doctor
./dev-workflows update --scope user --version 0.1.3 --guidance auto --dry-run
./dev-workflows update --scope user --version 0.1.3 --guidance auto
./dev-workflows doctor
```

更新只使用本次发布包内的内容。`--version` 用来核对目标版本，省略时使用当前程序版本。不联网下载，也不按最新探测结果补装工具或能力包。某个旧版工具只安装了部分包时，升级后仍保留这些选择。只更新某一包可用 `--tool codex --pack quality`。涉及 Cursor 共用文件时，会把同一份文件所关联的登记列在一起。

`install` 用于新增技能。遇到旧版本冲突时，先运行 `update --dry-run`，再决定是否升级。

## 管理器与命令查找

`install`、`update` 都会安装管理器。只需要命令行程序时可单独运行 `./dev-workflows install --manager-only --dry-run`，核对后去掉 `--dry-run`。已存在且未登记的同名文件会保留，管理器不会接管它。

看到 `zsh: command not found: dev-workflows` 时，先用解压目录下的 `./dev-workflows`。旧版安装只分发了技能。0.1.3 会把可执行文件放到 `~/.local/bin`，不会编辑 `PATH`、`.zshrc` 或系统设置。可这样检查命令来源和版本。

```sh
command -v dev-workflows
"$HOME/.local/bin/dev-workflows" version
"$HOME/.local/bin/dev-workflows" doctor
```

当 `command -v` 返回这里安装的路径后，可在任意业务项目中运行 `dev-workflows doctor`。否则继续用完整路径。Windows PowerShell 可用 `& "$HOME\.local\bin\dev-workflows.exe" doctor`。

## 协作约定如何生效

新客户端默认使用 `--guidance auto`，老用户和重复安装默认保持原来的选择。`auto` 仅在能安全新增时启用，已有同名入口会提示原因。`required` 要求所有指定入口都能安全准备，遇到冲突整批停止。`off` 只移除本工具创建且未被改动的约定。可以随时运行 `./dev-workflows guidance` 查看[三条原文](session-guidance.md)。

| 客户端 | 自动新增的入口 | 如何验证 |
|---|---|---|
| Codex | `~/.codex/AGENTS.md`。仅当该文件和 `AGENTS.override.md` 都不存在时创建 | 新建本地会话，检查是否先读所需技能 |
| Claude Code | `~/.claude/rules/dev-workflows.md`，适用于所有文件 | 新会话用 `/context all` 核对内存文件和实际调用记录。原 `CLAUDE.md` 和其他规则保持原样 |
| Cursor | `~/.cursor/plugins/local/dev-workflows-guidance/` 下的独立规则插件，含 `alwaysApply: true`，不添加第二套技能 | 执行 `Developer: Reload Window`，在插件和规则清单核对后新建会话。组织策略可能限制本地插件 |

已有 Codex 说明时，默认保留并跳过。macOS 或 Linux 用户若希望额外加载约定，可显式预览 `./dev-workflows update --tool codex --codex-hook --dry-run`。仅在 `~/.codex/hooks.json` 不存在时新增独立 `SessionStart` 钩子，执行固定用户路径下的 `dev-workflows guidance`。确认后去掉 `--dry-run`，在 Codex 的 `/hooks` 中自行审阅信任。已有托管的 `AGENTS.md` 时，先用 `--guidance off` 停用。不会合并他人钩子或改动信任设置。

`CODEX_HOME` 或 `CLAUDE_CONFIG_DIR` 指向非标准路径时，自动配置会提示跳过。规则无法加载时，可将 `guidance` 输出用于当前会话。`doctor` 只核对文件和登记。客户端是否实际加载、是否选对技能以及执行结果需要分别判断。

只对一个已安装客户端调整约定时，先预览再执行。例如只停用 Claude Code 的约定。

```sh
./dev-workflows update --tool claude-code --guidance off --dry-run
./dev-workflows update --tool claude-code --guidance off
```

## 回滚、中断恢复与卸载

请保留解压出的程序。回滚到首次升级前会一并移除那次新增的管理器，完整卸载也会移除管理器。Windows 请始终从解压目录执行这些命令，以免正在使用的程序无法移除。

| 目标 | 先执行预览 | 确认后 |
|---|---|---|
| 撤销上一次有效升级或约定调整 | `./dev-workflows rollback --dry-run` | `./dev-workflows rollback` |
| 处理 `doctor` 报告的中断操作 | `./dev-workflows recover --dry-run` | `./dev-workflows recover` |
| 仅卸载 Cursor 对质量包的选装 | `./dev-workflows uninstall --tool cursor --pack quality --dry-run` | `./dev-workflows uninstall --tool cursor --pack quality` |
| 卸载全部已登记内容 | `./dev-workflows uninstall --scope user --dry-run` | `./dev-workflows uninstall --scope user` |

- `~/.dev-workflows/previous.json` 保留最近一次有实际变化的 `update` 快照。重复执行且内容一致时保留快照。下一次有效升级会替换快照，成功回滚或执行有变更的 `install`、`uninstall` 会清除它。先核对预览的提示。
- `~/.dev-workflows/pending.json` 用于恢复中断的操作。不要手删日志。普通写入失败会尝试自动撤销。如果文件、快照或记录发生了无法核实的变化，先保存手工内容并核查路径。恢复时使用同一份发布程序。恢复机制不能代替设备备份。
- 若在日志发布前强制终止，技能、管理器和规则尚未开始改动。此时可能在 `~/.dev-workflows` 中留下隐藏暂存文件。没有有效日志时 `recover` 不会猜测文件归属或批量清理。请先用 `doctor` 复核安装。
- 回滚会重新预检启用的约定、原升级范围及共享依赖。若期间出现了新的 Codex 覆盖指令或同名 Cursor 插件，回滚会保留快照并报告冲突。保留新建的用户规则目录。0.1.3 分包登记存在而总登记丢失时，停止写入并核对备份。
- `uninstall --tool codex` 会移除该工具所有已登记包。只卸载非基础包时指定 `--pack`。仍有其他包依赖 `core` 时不能单删基础包。Cursor 仍复用来源时，先移除对应的 Cursor 选装，或显式同时选择来源与 Cursor。移除最后一个工具后才会自动移除管理器。
- 升级、回滚和卸载遇到手工编辑或来源不明的文件会停止。管理器不会强制覆盖、沿链接写入或递归删除整个用户目录。

## 诊断

1. 先看 `doctor --tool 工具名 --pack all`。仅试用部分包时改成相应选择。文件检查通过后重新打开会话，核对技能菜单、当前用户、工作区及客户端策略。
2. 未检测到工具时显式传入 `--tool`。显式指定会准备其标准目录，即使客户端尚未安装。自定义配置目录、远程容器、云端会话和组织禁用的入口需分别核实。
3. 遇到冲突先保存手工内容，检查报告给出的路径。分包登记位于 `~/.dev-workflows/installs/<工具>/<能力包>.json`，管理器和约定登记位于 `~/.dev-workflows/state.json`。切勿直接删除整个技能根目录、个人配置或共享登记。
4. 无法确认菜单和实际执行时记为未验证。提交问题时附工具版本、安装器版本、命令与脱敏诊断结果。诊断里可能有本地用户名和路径，不要发送凭据或业务原文。

### 共享登记缺失时

Cursor 复用其他工具的技能时，安装器会在 `~/.dev-workflows/shared/cursor/` 按包保存来源。若 `doctor` 报告缺少 `quality.json`，先核对显示的工具和路径。仅在原先确认使用 Cursor 质量包时，按以下步骤操作。

```sh
./dev-workflows install --tool cursor --pack quality --dry-run
./dev-workflows install --tool cursor --pack quality
./dev-workflows doctor
```

对于新版单份登记丢失的情形，预览应只显示需要补的登记文件。若来源已被手工修改、记录互相冲突，或预览出现意外技能文件，先核查来源和差异。

以上步骤只适用于同版本补登记。若登记和来源记录均丢失，现有数据可能无法还原选装范围。请对照原安装命令，用原版本的 `doctor --tool cursor --pack 包名` 核实。不要因为其他客户端装了某个包就推断 Cursor 也选装过。

可在[命令参考](cli.md)查阅参数、退出码和共享规则。
