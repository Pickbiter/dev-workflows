# dev-workflows 0.1.5 · 安装与升级指南

一次用户级安装，可以在多个项目中使用。预编译包无需 Git、Go、Python 或管理员权限。先准备好要使用的本地客户端，管理器不会安装或登录客户端。

[全新安装](#全新安装) · [命令查找](#管理器与命令查找) · [升级](#升级已有安装) · [回滚与卸载](#回滚中断恢复与卸载) · [实际使用](usage.md)

## 下载和校验

从 [v0.1.5 的 Assets](https://github.com/Pickbiter/dev-workflows/releases/tag/v0.1.5) 下载一个对应的 ZIP 和同版本 [SHA256SUMS](https://github.com/Pickbiter/dev-workflows/releases/download/v0.1.5/SHA256SUMS)，放在同一目录。页面上的 `Source code` 需要自行编译。

| 系统 | 如何选择 |
|---|---|
| macOS | 在“关于本机”看芯片。Apple 芯片选 `darwin-arm64`，Intel 选 `darwin-amd64` |
| Linux | `uname -m` 显示 `x86_64` 选 `linux-amd64`，`aarch64` 或 `arm64` 选 `linux-arm64` |
| Windows | 在系统设置看系统类型。x64 选 `windows-amd64`，ARM64 选 `windows-arm64` |

在下载目录**只复制匹配你系统和处理器的那一条**。命令会查找指定文件的校验值并自动比较。看到 `OK` 后再解压。缺少文件、没有匹配项或校验失败时请停止，重新核对下载来源与版本。发行包未经开发者证书签名或公证，请遵循设备策略。

**macOS · Apple 芯片**

```sh
grep -E '^[[:xdigit:]]{64}  dev-workflows-0[.]1[.]5-darwin-arm64[.]zip$' SHA256SUMS | shasum -a 256 -c -
```

**macOS · Intel**

```sh
grep -E '^[[:xdigit:]]{64}  dev-workflows-0[.]1[.]5-darwin-amd64[.]zip$' SHA256SUMS | shasum -a 256 -c -
```

**Linux · x86-64**

```sh
grep -E '^[[:xdigit:]]{64}  dev-workflows-0[.]1[.]5-linux-amd64[.]zip$' SHA256SUMS | sha256sum -c -
```

**Linux · ARM64**

```sh
grep -E '^[[:xdigit:]]{64}  dev-workflows-0[.]1[.]5-linux-arm64[.]zip$' SHA256SUMS | sha256sum -c -
```

**Windows · x64**

```powershell
if ((Get-Content -LiteralPath .\SHA256SUMS -ErrorAction Stop) -contains ((Get-FileHash -LiteralPath .\dev-workflows-0.1.5-windows-amd64.zip -Algorithm SHA256 -ErrorAction Stop).Hash + '  dev-workflows-0.1.5-windows-amd64.zip')) { 'OK' } else { throw 'SHA256 FAIL' }
```

**Windows · ARM64**

```powershell
if ((Get-Content -LiteralPath .\SHA256SUMS -ErrorAction Stop) -contains ((Get-FileHash -LiteralPath .\dev-workflows-0.1.5-windows-arm64.zip -Algorithm SHA256 -ErrorAction Stop).Hash + '  dev-workflows-0.1.5-windows-arm64.zip')) { 'OK' } else { throw 'SHA256 FAIL' }
```

## 全新安装

已安装旧版请直接看[升级步骤](#升级已有安装)。新用户解压整个 ZIP，在解压目录打开终端。**按当前终端选一条运行**，这样安装完成即可在当前终端切换到其他目录使用短命令。请保留解压目录，方便以后维护。

**Zsh**（macOS 常用）

```zsh
source ./setup.zsh
```

**Bash**（Linux 常用）

```bash
source ./setup.bash
```

**PowerShell**（Windows，开头的点和空格都要保留）

```powershell
. .\setup.ps1
```

也可双击 macOS 的 `安装工作流.command` 或 Windows 的 `dev-workflows.exe`。成功后按提示输入 `y` 可在该窗口打开临时 Bash 或 PowerShell。退出这个终端会结束临时启用，其他已打开的终端保持原样。

只运行程序时，macOS 和 Linux 用 `./dev-workflows setup`，Windows 用 `.\dev-workflows.exe setup`。该程序无法替父终端定义命令，请按安装结果的提示[启用当前终端](#管理器与命令查找)。PowerShell 策略不允许运行脚本时可用程序完整路径。解压丢失执行权限时，核实文件来源后可运行 `chmod u+x ./dev-workflows`。

### 选择安装范围

1. 检查主目录和带 `[x]` 的客户端。自动选择只采用能找到程序的客户端。配置目录、缓存或历史登记只能说明曾经使用过。管理器不会启动探测到的程序或读取登录信息。
2. 默认全选 5 包、12 项技能。每次输入一条选择指令会重新预览。输入 `d` 查看文件明细，特别留意移除项和上次回滚快照。
3. 单独输入 `y` 并回车后安装。直接回车、`q` 或结束输入均取消，取消前不会写入。

| 向导输入 | 效果 |
|---|---|
| `t 1,3` | 只选 Codex 和 Cursor。编号 2 是 Claude Code |
| `t all` 或 `t auto` | 手动选择全部三个客户端，或恢复自动选择。即使未检测到程序也可手动指定 |
| `p 4,5` 或 `p all` | 工程和质量包自动带上基础包，共 9 项。`p all` 恢复全选 |
| `g keep` | 保留现有协作约定，新客户端跳过新增 |
| `g auto` 或 `g required` | 尝试安全新增，或要求全部所选入口可用 |
| `g off` | **停用并移除**未被改动的托管约定，预览会列出文件。个人文件始终保留 |
| `c` | 查看命令入口选项。`c off` 停用附加入口和启用脚本，保留管理器 |
| `l custom` 或 `l standard` | 针对启用了自定义目录的客户端，选择环境变量指定的位置或标准位置 |

安装按包追加。首次选 `p 4,5` 会显示本次复核 `9/9`、已登记总计 9。全量安装后再选 `p 4,5` 仍会复核 9 项，另保留 3 项，总计 12。未选的包和客户端不会因这次选择而卸载。

### 安装后验证

看到当前终端已启用且没有同名冲突后，切换到其他目录执行。

```sh
dev-workflows version
```

首行应显示 `dev-workflows 0.1.5`。然后检查已登记范围。

```sh
dev-workflows doctor
```

全包应当每个目标显示 `12/12`。`doctor` 核对文件与登记。接着重载 Cursor 窗口，在各客户端打开新会话，按[使用指南](usage.md)检查菜单和实际调用。

## 管理器与命令查找

**当前终端**通过 `source` 或 PowerShell 点加载运行安装脚本。安装复核成功后，如当前没有同名命令，会在该终端定义一个函数，直接调用管理器。安装脚本不改 PATH 和已有启动文件。取消、预览、失败、停用入口时不会新增该函数。已有同名入口时会予以保留，请先用 `type -a dev-workflows` 或 `Get-Command dev-workflows -All` 核对来源。

**新终端**会重新查找命令。已有 `~/.local/bin` 在 PATH 中，或管理器在 PATH 中已有的安全 `~/bin` 建立了转发入口时，可直接用短命令。也可在向导明确选择创建缺失的启动文件。新窗口里请用 `dev-workflows version` 验证。既有启动文件、别名、其他同名程序和设备策略都可能影响解析。

遇到 `command not found` 且没有同名冲突时，按所用终端加载一次即可，无需重装。

**Zsh 或 Bash**

```sh
source "$HOME/.dev-workflows/shell/activate.sh"
```

**Windows PowerShell 或 PowerShell 7**

```powershell
. "$HOME\.dev-workflows\shell\activate.ps1"
```

已有其他同名程序、选择了 `c off` 或脚本受限时，直接用完整路径。若安装管理器会抢先解析其他程序，安装会停止。

**macOS 或 Linux**

```sh
"$HOME/.local/bin/dev-workflows" doctor
```

**Windows PowerShell 或 PowerShell 7**

```powershell
& "$HOME\.local\bin\dev-workflows.exe" doctor
```

| 命令入口 | 写入范围 |
|---|---|
| 默认 `auto` | 管理器和 `~/.dev-workflows/shell/` 下的启用脚本。仅在必要且安全时使用已有 PATH 中的 `~/bin` |
| `off` | 跳过或移除未改动的托管附加入口与启用脚本。已打开的终端可能仍保留原函数，关闭窗口即可 |
| `zsh` 或 `bash` | 明确选 `c zsh` 或 `c bash` 后，只尝试新建缺失的 `~/.zshrc` 或 `~/.bashrc`。只有加载该文件的新窗口生效 |
| `pwsh` 或 `powershell` | 只尝试新建缺失的 `~/Documents/PowerShell/Microsoft.PowerShell_profile.ps1` 或 `~/Documents/WindowsPowerShell/Microsoft.PowerShell_profile.ps1`。重定向和设备策略可能影响加载 |

选定的启动文件已存在时，即使为空也会保留。改选 `c auto` 即可继续。旧用户可预览 `./dev-workflows update --command-mode auto --dry-run`。脚本和启动文件被手动修改后会触发保护。仅安装管理器时可预览 `./dev-workflows install --manager-only --dry-run`。

## 自定义客户端目录

设置了 `CODEX_HOME` 或 `CLAUDE_CONFIG_DIR` 的新用户，向导会要求明确选择。`l custom` 会在预览中展示目标。命令行在 `setup` 或 `install` 后加 `--profile-mode custom`。`l standard` 或 `--profile-mode standard` 使用标准目录，当前客户端可能不会加载。普通 `install` 延续标准目录默认行为，遇到非标准环境会提示核对。

- Codex 的用户技能仍放在 `~/.agents/skills`，约定、覆盖检查和显式钩子使用选定的 Codex 配置目录。
- Claude Code 的技能和规则分别使用所选配置目录下的 `skills` 和 `rules`。Cursor 不自动复用自定义 Claude 目录下的技能。
- 自定义目录须由环境变量给出绝对路径。它必须是当前用户主目录内已存在的独立目录，不能是链接、项目目录、受保护路径或其他工具目录，两个目录不能重叠。主目录外的配置请单独核对，不会自动写入。
- 绑定后使用原环境运行诊断、升级、恢复和卸载。路径不一致时会停止并提示原位置。若要切换，请先在原环境核对并卸载相应客户端，再重新选择。不会搬迁用户设置。

## 预览和脚本安装

下文维护操作在解压目录运行，Windows PowerShell 把 `./dev-workflows` 换成 `.\dev-workflows.exe`。每个代码块只做一件事。**只想查看影响时，只运行带 `--dry-run` 的命令。** 交互终端里的写入命令还会显示变更并要求确认，`--yes` 跳过确认。管道、重定向和 `--json` 延用非交互行为，自动化应明确区分预览与执行。

只预览 Codex 全量安装。

```sh
./dev-workflows setup --tool codex --dry-run
```

自动化确认范围后才运行下方命令。它会直接写入。

```sh
./dev-workflows setup --tool codex --yes
```

`install` 未指定包时仅安装 `core`。已有产品和 UI 的开发者可预览工程和质量包。

```sh
./dev-workflows install --tool codex --pack engineering --pack quality --dry-run
```

产品和设计成员也可在 PowerShell 预览为两个客户端选装。

```powershell
.\dev-workflows.exe install --tool claude-code --tool cursor --pack product --pack design --dry-run
```

确认后去掉对应命令的 `--dry-run` 再运行。`--tool all` 对新安装等同于 `t auto`，手动指定全部使用 `--tool codex --tool claude-code --tool cursor`。

## 升级已有安装

支持从 0.1.0 至 0.1.4 的已识别版本升级。保留原安装，在 **0.1.5 解压目录**先核对程序版本。

```sh
./dev-workflows version
```

只预览升级。

```sh
./dev-workflows update --version 0.1.5 --dry-run
```

确认版本、联动包与快照提示后，单独运行升级。

```sh
./dev-workflows update --version 0.1.5
```

升级后按[命令查找说明](#管理器与命令查找)启用当前终端，运行 `dev-workflows doctor`。升级不会自动下载，保留已有能力包、协作约定和入口偏好。0.1.0 至 0.1.2 首次升级会新增管理器。0.1.3 和 0.1.4 会核验原管理器来源，自编译版本无法确认时请保留原文件，用原程序核对。若提示操作中断，请先用原版程序检查 `recover --dry-run`。

局部升级可加 `--tool codex --pack quality`。共用技能的登记会一起升级，未选的独立插件保留原版。升级后可用向导追加客户端或能力包。

## 整理 Cursor 独立副本

先装 Cursor 后装其他客户端时，已有副本会保留。以下命令仅预览。

```sh
./dev-workflows optimize --dry-run
```

**下一步会移除已列出的独立副本，并替换上次回滚快照。** 希望改为共享且已经核对文件和来源时，再单独执行。

```sh
./dev-workflows optimize
```

可加 `--pack quality` 限定范围。只整理本工具登记、同版本且内容完整的副本，优先复用 Codex，其次为标准目录下的 Claude Code。遇到额外文件、手改或登记异常会停止。执行后用 `./dev-workflows doctor --tool cursor` 复核，再重载窗口。没有实际变更时会保留原快照。


## 协作约定如何生效

新客户端默认使用 `--guidance auto`，老用户和重复安装默认保持原来的选择。`auto` 仅在能安全新增时启用，已有同名入口会提示原因。`required` 要求所有指定入口都能安全准备，遇到冲突整批停止。`keep` 保留原有约定且不新增。`off` 只移除本工具创建且未被改动的约定。可以随时运行 `./dev-workflows guidance` 查看[三条原文](session-guidance.md)。

| 客户端 | 自动新增的入口 | 如何验证 |
|---|---|---|
| Codex | `~/.codex/AGENTS.md`。仅当该文件和 `AGENTS.override.md` 都不存在时创建 | 新建本地会话，检查是否先读所需技能 |
| Claude Code | `~/.claude/rules/dev-workflows.md`，适用于所有文件 | 新会话用 `/context all` 核对内存文件和实际调用记录。原 `CLAUDE.md` 和其他规则保持原样 |
| Cursor | `~/.cursor/plugins/local/dev-workflows-guidance/` 下的独立规则插件，含 `alwaysApply: true`，不添加第二套技能 | 执行 `Developer: Reload Window`，在插件和规则清单核对后新建会话。组织策略可能限制本地插件 |

已有 Codex 说明时，默认保留并跳过。macOS 或 Linux 用户若希望额外加载约定，可显式预览 `./dev-workflows update --tool codex --codex-hook --dry-run`。仅在 `~/.codex/hooks.json` 不存在时新增独立 `SessionStart` 钩子，执行固定用户路径下的 `dev-workflows guidance`。确认后去掉 `--dry-run`，在 Codex 的 `/hooks` 中自行审阅信任。已有托管的 `AGENTS.md` 时，先用 `--guidance off` 停用。不会合并他人钩子或改动信任设置。

选择自定义目录后，以上入口随之调整。已有非标准环境但只安装到标准目录时，自动配置会提示跳过。规则无法加载时，可将 `guidance` 输出用于当前会话。`doctor` 只核对文件和登记。客户端是否实际加载、是否选对技能以及执行结果需要分别判断。

只对一个已安装客户端调整约定时，先预览再执行。例如只停用 Claude Code 的约定。

```sh
./dev-workflows update --tool claude-code --guidance off --dry-run
```

核对将移除的托管规则后，确认执行停用。

```sh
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
- 在其他进程或从解压目录卸载时，已经打开的终端可能还保留本次加载的临时函数。下次调用会报告入口已移除并清理该函数。关闭终端也可结束临时启用。
- `~/.dev-workflows/pending.json` 用于恢复中断的操作。不要手删日志。普通写入失败会尝试自动撤销。如果文件、快照或记录发生了无法核实的变化，先保存手工内容并核查路径。恢复时使用同一份发布程序。恢复机制不能代替设备备份。
- 若在日志发布前强制终止，技能、管理器和规则尚未开始改动。此时可能在 `~/.dev-workflows` 中留下隐藏暂存文件。没有有效日志时 `recover` 不会猜测文件归属或批量清理。请先用 `doctor` 复核安装。
- 回滚会重新预检启用的约定、原升级范围及共享依赖。若期间出现了新的 Codex 覆盖指令或同名 Cursor 插件，回滚会保留快照并报告冲突。保留新建的用户规则目录。0.1.3 及以上版本分包登记存在而总登记丢失时，停止写入并核对备份。
- `uninstall --tool codex` 会移除该工具所有已登记包。只卸载非基础包时指定 `--pack`。仍有其他包依赖 `core` 时不能单删基础包。Cursor 仍复用来源时，先移除对应的 Cursor 选装，或显式同时选择来源与 Cursor。移除最后一个工具后才会自动移除管理器。
- 升级、回滚和卸载遇到手工编辑或来源不明的文件会停止。管理器不会强制覆盖、沿链接写入或递归删除整个用户目录。

## 诊断

首次运行 `doctor` 提示未安装时，请按[全新安装](#全新安装)启用。只有已登记的旧版本才需要升级。已登记但缺包时按提示补装，遇到改动或冲突时先核对列出的路径。`doctor --json` 会分别报告 `not-installed`、`installed`、`outdated`、`incomplete`、`conflict` 或 `interrupted`。

1. 在解压目录运行 `./dev-workflows doctor --tool 工具名 --pack all`。仅试用部分包时改成相应选择。文件检查通过后重新打开会话，核对技能菜单、当前用户、工作区及客户端策略。
2. 未检测到工具时显式传入 `--tool`。显式指定会准备所选目标，即使客户端尚未安装。自定义配置目录、远程容器、云端会话和组织禁用的入口需分别核实。
3. 遇到冲突先保存手工内容，检查报告给出的路径。分包登记位于 `~/.dev-workflows/installs/<工具>/<能力包>.json`，管理器和约定登记位于 `~/.dev-workflows/state.json`。切勿直接删除整个技能根目录、个人配置或共享登记。
4. 无法确认菜单和实际执行时记为未验证。提交问题时附工具版本、安装器版本、命令与脱敏诊断结果。诊断里可能有本地用户名和路径，不要发送凭据或业务原文。

### 共享登记缺失时

Cursor 复用其他工具的技能时，安装器会在 `~/.dev-workflows/shared/cursor/` 按包保存来源。若 `doctor` 报告缺少 `quality.json`，先核对显示的工具和路径。仅在原先确认使用 Cursor 质量包时，按以下步骤操作。

```sh
./dev-workflows install --tool cursor --pack quality --dry-run
```

确认只有原来的登记缺失，再执行补登记。

```sh
./dev-workflows install --tool cursor --pack quality
```

完成后复核。

```sh
./dev-workflows doctor
```

对于新版单份登记丢失的情形，预览应只显示需要补的登记文件。若来源已被手工修改、记录互相冲突，或预览出现意外技能文件，先核查来源和差异。

以上步骤只适用于同版本补登记。若登记和来源记录均丢失，现有数据可能无法还原选装范围。请对照原安装命令，用原版本的 `doctor --tool cursor --pack 包名` 核实。不要因为其他客户端装了某个包就推断 Cursor 也选装过。

可在[命令参考](cli.md)查阅参数、退出码和共享规则。
