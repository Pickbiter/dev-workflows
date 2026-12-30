# dev-workflows 0.1.4 · 安装与升级指南

一次用户级安装可供多个项目使用。预编译包无需 Git、Go、Python 或管理员权限。先准备你要使用的本地客户端。管理器不会替你安装或登录 Codex、Claude Code 和 Cursor。

[全新安装](#全新安装) · [升级已有安装](#升级已有安装) · [找不到命令](#管理器与命令查找) · [回滚和卸载](#回滚中断恢复与卸载) · [使用示例](usage.md)

## 下载和校验

在 [v0.1.4 的 Assets](https://github.com/Pickbiter/dev-workflows/releases/tag/v0.1.4) 下载对应的 `dev-workflows-0.1.4-系统-架构.zip` 和 [SHA256SUMS](https://github.com/Pickbiter/dev-workflows/releases/download/v0.1.4/SHA256SUMS)。页面上的 `Source code` 是源码，需要自行编译。

| 系统 | 查看架构 | 文件名末尾 |
|---|---|---|
| macOS | 在“关于本机”查看芯片 | Apple 芯片用 `darwin-arm64.zip`，Intel 用 `darwin-amd64.zip` |
| Windows | 在“设置 → 系统 → 系统信息”查看系统类型 | 基于 x64 的处理器用 `windows-amd64.zip`，ARM64 用 `windows-arm64.zip` |
| Linux | 在终端运行 `uname -m` | `x86_64` 用 `linux-amd64.zip`，`aarch64` 或 `arm64` 用 `linux-arm64.zip` |

在下载目录算出 ZIP 的 SHA-256。将示例文件名替换成实际下载的文件名。

```sh
# macOS · Apple 芯片
shasum -a 256 dev-workflows-0.1.4-darwin-arm64.zip

# Linux · x86-64
sha256sum dev-workflows-0.1.4-linux-amd64.zip
```

```powershell
# Windows · x64
Get-FileHash .\dev-workflows-0.1.4-windows-amd64.zip -Algorithm SHA256
```

对照 `SHA256SUMS` 中同名文件的 64 位十六进制值，忽略大小写。不一致时请停止。核对通过后解压到自己的工具目录，保留整个解压目录以便以后升级或卸载。校验值用于检查下载内容是否一致。此版本未做开发者证书签名或公证。受管设备请遵循组织要求。

## 全新安装

已安装旧版请看[升级已有安装](#升级已有安装)。新用户先解压整个 ZIP。以下方式都会先展示预览，未确认时不写入。

| 系统 | 启动向导 | 在解压目录手动运行 |
|---|---|---|
| macOS | 双击 `安装工作流.command` | `./dev-workflows setup` |
| Windows | 双击 `dev-workflows.exe` | PowerShell 运行 `.\dev-workflows.exe setup` |
| Linux | 打开终端 | `./dev-workflows setup` |

若系统阻止启动，请核对下载来源和校验值，遵循设备管理策略。若解压程序丢失了执行位，可在确认可信后对解压目录中的 `dev-workflows` 执行 `chmod u+x ./dev-workflows`，再用终端启动。下文 PowerShell 把 `./dev-workflows` 换成 `.\dev-workflows.exe`。

### 选择安装范围

1. 核对当前用户目录及带 `[x]` 的客户端。默认选择有本地线索或安装登记的工具，包括已知路径下的 ChatGPT 内置 Codex。仅检测到配置目录时，请确认仍在使用它。管理器不启动客户端、不读取登录信息。
2. 默认选择全部 5 包、12 项技能。无需调整时，直接输入 `y` 并回车。按回车、输入 `q` 或关闭输入均取消。需要修改时，每次输入一行，向导会重新预览。
3. 安装完成后，逐个查看目标客户端的复核结果。安装全包应显示 `12/12`。协作约定可能因为已有个人规则而跳过，技能仍可使用。重载 Cursor 窗口，在新会话按[使用指南](usage.md)试用。

| 输入 | 作用 |
|---|---|
| `t 1,3` | 只选 Codex 和 Cursor。编号 2 为 Claude Code |
| `t all` 或 `t auto` | 前者手动全选三个客户端，后者恢复自动检测。没有检测到任何客户端时也可以手动选择 |
| `p 4,5` 或 `p all` | 选工程和质量包，自动附带基础包，共 9 项。`p all` 恢复全部 |
| `g off` 或 `g auto` | 跳过或尝试安全新增协作约定。已托管的约定选 `off` 会预览移除 |
| `c` 或 `c off` | 展示命令入口选项，或停用附加入口并保留管理器 |
| `d` | 展开新增、替换和移除的文件路径 |

选择只决定本次安装范围，不会卸载未选客户端。菜单没有显示期望的工具时，先检查是否勾选，必要时用 `t 1,2,3` 明确指定。管理器只写标准用户目录。若指定了自定义 `CODEX_HOME` 或 `CLAUDE_CONFIG_DIR`，按提示检查客户端实际读取的位置，不会对自定义目录做迁移。

### 非交互安装

需要复现相同选择时，请在预览和执行时都明确指定工具。以下命令只为 Codex 安装全包。`--dry-run` 只预览，`--yes` 跳过确认并在安装后按所选范围复核。脚本可给两者分别追加 `--json`。

```sh
./dev-workflows setup --tool codex --dry-run
./dev-workflows setup --tool codex --yes
./dev-workflows doctor --tool codex --pack all
```

命令行的 `--tool all` 表示按检测和已有登记选择，与向导的 `t auto` 一致。即使未检测到，也可以重复传入 `--tool codex --tool claude-code --tool cursor` 指定全部。省略参数运行 `doctor` 时优先检查已登记范围，无法发现一直没选中的工具。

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
.\dev-workflows.exe doctor --tool claude-code --tool cursor --pack product --pack design
```

`install` 不指定 `--pack` 时只安装 `core`。重复安装会复核文件，后加能力包会保留已有能力。技能或管理器名称冲突、已登记内容变化时整批停止。当前只支持用户级安装。

## 升级已有安装

保留原安装。使用 **0.1.4 解压目录内的程序**，先核对版本和预览。支持从 0.1.0 至 0.1.3 的已识别发布包升级。预览符合预期后再执行后两行。

```sh
./dev-workflows version
./dev-workflows update --version 0.1.4 --dry-run
./dev-workflows update --version 0.1.4
./dev-workflows doctor
```

- 升级使用当前包的内容，保留既有选装范围、协作约定和命令入口偏好。0.1.0 至 0.1.2 原来没有管理器，升级会新增管理器。想启用统一约定时，在两条 `update` 命令都加 `--guidance auto`。
- 对 0.1.3 管理器会核验来源和内容，再替换为本包版本。若提示无法核对自编译管理器，请保留原文件，用原程序查看登记和卸载预览。不要手工覆盖可执行文件或删除登记。
- 单独升级可加 `--tool codex --pack quality`。共享同一份技能的登记会一起升级，未选中的独立插件不会随之改写。升级完成后再用 `setup` 追加工具或能力包。
- 旧版存在未完成操作时，请先用原版程序检查 `recover --dry-run`。已存在需要保留的回滚快照时，请先决定是否回滚，新的有效升级将替换它。

## 管理器与命令查找

使用技能只需打开客户端新会话。管理器用于诊断、升级、整理和卸载。`setup`、`install` 和 `update` 都会准备用户级管理器。只安装管理器可用 `./dev-workflows install --manager-only --dry-run` 预览，确认后去掉 `--dry-run`。

遇到 `command not found: dev-workflows` 时，在任何目录都可以直接运行下面的完整命令。无需修改终端配置。

```sh
# macOS 和 Linux
"$HOME/.local/bin/dev-workflows" doctor
```

```powershell
# Windows PowerShell
& "$HOME\.local\bin\dev-workflows.exe" doctor
```

安装结果中，查看约定和整理副本的提示也会给出可直接复制的命令。需要其他操作时，将完整命令末尾的 `doctor` 换成 `list`、`guidance` 或 `optimize --dry-run`。

若安装结果提示可以直接使用短命令，请通过 `command -v dev-workflows` 或 PowerShell 的 `Get-Command dev-workflows` 核对来源。若发现其他同名程序，请使用完整路径。若新建管理器会抢先于现有命令被找到，安装器会停止并提示核对 PATH。

| 命令入口 | 写入范围 |
|---|---|
| 首次安装默认 `auto` | 优先使用 PATH 中的 `~/.local/bin`。否则仅在既有用户 `~/bin` 已位于 PATH、检查通过且无同名命令时创建转发入口。其余情况显示完整命令。不会修改 PATH 或已有配置 |
| `off` | 保留管理器，跳过或移除本工具登记且内容未变的附加入口 |
| `zsh` 或 `bash` | 仅在明确选择时，分别尝试新建缺失的 `~/.zshrc` 或 `~/.bashrc`，提供命令函数。已有文件即停止，改用完整路径或 `c off` |
| `pwsh` 或 `powershell` | 明确选择时，仅尝试新建缺失的 `~/Documents/PowerShell/Microsoft.PowerShell_profile.ps1` 或 `~/Documents/WindowsPowerShell/Microsoft.PowerShell_profile.ps1`。受重定向和设备策略影响时请使用完整路径 |

向导输入 `c zsh` 等可查看预览。已安装用户可以从解压目录运行 `./dev-workflows update --command-mode auto --dry-run` 重新检查入口。要停用改用 `--command-mode off`，核对后去掉 `--dry-run`。显式创建启动文件后，请打开会加载该文件的新终端验证。管理器不会猜测终端别名，也不会改写已有启动文件。用户后来编辑过的托管文件会触发保护。

## 整理 Cursor 独立副本

首次同时安装时，Cursor 可复用同版本的 Codex 或 Claude Code 技能。先装 Cursor 再装其他客户端时，安装器保留 Cursor 原副本并给出提示。若希望改为共享，先核对要移除的独立文件和目标来源。

```sh
./dev-workflows optimize --dry-run
./dev-workflows optimize
./dev-workflows doctor --tool cursor
```

可在前两行加 `--pack quality` 限定范围。只有本工具登记、版本与当前包一致且内容完整的副本才可整理，优先 Codex，其次 Claude Code。存在额外文件、手改内容或登记异常时会停止。整理后保留 Cursor 的选装记录，重载窗口并检查实际可见性。如需恢复独立副本，可在下一次有效变更前使用 `rollback`。没有可整理的副本时不会覆盖回滚快照。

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
| 撤销上一次有效升级、入口调整或整理 | `./dev-workflows rollback --dry-run` | `./dev-workflows rollback` |
| 处理 `doctor` 报告的中断操作 | `./dev-workflows recover --dry-run` | `./dev-workflows recover` |
| 仅卸载 Cursor 对质量包的选装 | `./dev-workflows uninstall --tool cursor --pack quality --dry-run` | `./dev-workflows uninstall --tool cursor --pack quality` |
| 卸载全部已登记内容 | `./dev-workflows uninstall --scope user --dry-run` | `./dev-workflows uninstall --scope user` |

- `~/.dev-workflows/previous.json` 保留最近一次有实际变化的 `update` 或 `optimize` 快照。重复执行且内容一致时保留快照。下一次有效升级或整理会替换快照，成功回滚或执行有变更的 `setup`、`install`、`uninstall` 会清除它。先核对预览的提示。
- `~/.dev-workflows/pending.json` 用于恢复中断的操作。不要手删日志。普通写入失败会尝试自动撤销。如果文件、快照或记录发生了无法核实的变化，先保存手工内容并核查路径。恢复时使用同一份发布程序。恢复机制不能代替设备备份。
- 若在日志发布前强制终止，技能、管理器和规则尚未开始改动。此时可能在 `~/.dev-workflows` 中留下隐藏暂存文件。没有有效日志时 `recover` 不会猜测文件归属或批量清理。请先用 `doctor` 复核安装。
- 回滚会重新预检启用的约定、原升级范围及共享依赖。若期间出现了新的 Codex 覆盖指令或同名 Cursor 插件，回滚会保留快照并报告冲突。保留新建的用户规则目录。0.1.3 及以上版本分包登记存在而总登记丢失时，停止写入并核对备份。
- `uninstall --tool codex` 会移除该工具所有已登记包。只卸载非基础包时指定 `--pack`。仍有其他包依赖 `core` 时不能单删基础包。Cursor 仍复用来源时，先移除对应的 Cursor 选装，或显式同时选择来源与 Cursor。移除最后一个工具后才会自动移除管理器。
- 升级、回滚和卸载遇到手工编辑或来源不明的文件会停止。管理器不会强制覆盖、沿链接写入或递归删除整个用户目录。

## 诊断

1. 在解压目录运行 `./dev-workflows doctor --tool 工具名 --pack all`。仅试用部分包时改成相应选择。文件检查通过后重新打开会话，核对技能菜单、当前用户、工作区及客户端策略。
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
