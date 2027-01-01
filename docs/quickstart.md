# dev-workflows 0.1.8 · 安装与升级指南

一次用户级安装，可以在多个项目中使用。预编译包无需 Git、Go、Python 或管理员权限。先准备好要使用的本地客户端，管理器不会安装或登录客户端。

[全新安装](#全新安装) · [命令查找](#管理器与命令查找) · [升级](#升级已有安装) · [回滚与卸载](#回滚中断恢复与卸载) · [实际使用](usage.md)

## 下载和校验

从 [v0.1.8 的 Assets](https://github.com/Pickbiter/dev-workflows/releases/tag/v0.1.8) 下载一个对应的 ZIP 和同版本 [SHA256SUMS](https://github.com/Pickbiter/dev-workflows/releases/download/v0.1.8/SHA256SUMS)，放在同一目录。页面上的 `Source code` 需要自行编译。

| 系统 | 如何选择 |
|---|---|
| macOS | 在“关于本机”看芯片。Apple 芯片选 `darwin-arm64`，Intel 选 `darwin-amd64` |
| Linux | `uname -m` 显示 `x86_64` 选 `linux-amd64`，`aarch64` 或 `arm64` 选 `linux-arm64` |
| Windows | 在系统设置看系统类型。x64 选 `windows-amd64`，ARM64 选 `windows-arm64` |

在下载目录**只复制匹配你系统和处理器的那一条**。命令会查找指定文件的校验值并自动比较。看到 `OK` 后再解压。缺少文件、没有匹配项或校验失败时请停止，重新核对下载来源与版本。发行包未经开发者证书签名或公证，请遵循设备策略。

**macOS · Apple 芯片**

```sh
grep -E '^[[:xdigit:]]{64}  dev-workflows-0[.]1[.]8-darwin-arm64[.]zip$' SHA256SUMS | shasum -a 256 -c -
```

**macOS · Intel**

```sh
grep -E '^[[:xdigit:]]{64}  dev-workflows-0[.]1[.]8-darwin-amd64[.]zip$' SHA256SUMS | shasum -a 256 -c -
```

**Linux · x86-64**

```sh
grep -E '^[[:xdigit:]]{64}  dev-workflows-0[.]1[.]8-linux-amd64[.]zip$' SHA256SUMS | sha256sum -c -
```

**Linux · ARM64**

```sh
grep -E '^[[:xdigit:]]{64}  dev-workflows-0[.]1[.]8-linux-arm64[.]zip$' SHA256SUMS | sha256sum -c -
```

**Windows · x64**

```powershell
if ((Get-Content -LiteralPath .\SHA256SUMS -ErrorAction Stop) -contains ((Get-FileHash -LiteralPath .\dev-workflows-0.1.8-windows-amd64.zip -Algorithm SHA256 -ErrorAction Stop).Hash + '  dev-workflows-0.1.8-windows-amd64.zip')) { 'OK' } else { throw 'SHA256 FAIL' }
```

**Windows · ARM64**

```powershell
if ((Get-Content -LiteralPath .\SHA256SUMS -ErrorAction Stop) -contains ((Get-FileHash -LiteralPath .\dev-workflows-0.1.8-windows-arm64.zip -Algorithm SHA256 -ErrorAction Stop).Hash + '  dev-workflows-0.1.8-windows-arm64.zip')) { 'OK' } else { throw 'SHA256 FAIL' }
```

## 全新安装

已安装旧版请直接看[升级步骤](#升级已有安装)。每个 ZIP 自带一个同名的顶层目录，例如 `dev-workflows-0.1.8-darwin-arm64/`。请完整解压到没有同名文件夹的位置，进入能看到程序、安装脚本和 `README.md` 的那一层，再打开终端。保留这个目录方便以后升级、回滚或卸载。

**按当前终端选一条运行**。安装复核成功后会尝试启用本终端和从这里启动的脚本。首次安装推荐选择已预览的 `c 1`。确认前检查「命令可用范围」下的新建文件和 PATH 变更。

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
3. **新终端、脚本和 IDE 都要使用命令时，保留推荐安装（`c 1`）。** 同时核对已有个人命令目录与可安全新增的交互、登录入口。只临时试用选 `c 2`，仅保留技能和管理器选 `c 3`。已安装用户默认沿用已有入口。
4. 单独输入 `y` 并回车后安装。直接回车、`q` 或结束输入均取消，取消前不会写入。

| 向导输入 | 效果 |
|---|---|
| `t 1,3` | 只选 Codex 和 Cursor。编号 2 是 Claude Code |
| `t all` 或 `t auto` | 手动选择全部三个客户端，或恢复自动选择。即使未检测到程序也可手动指定 |
| `p 4,5` 或 `p all` | 工程和质量包自动带上基础包，共 9 项。`p all` 恢复全选 |
| `g keep` | 保留现有协作约定，新客户端跳过新增 |
| `g auto` 或 `g required` | 尝试安全新增，或要求全部所选入口可用 |
| `g off` | **停用并移除**未被改动的托管约定，预览会列出文件。个人文件始终保留 |
| `c` | 查看本机支持的入口。`c 1` 重新推荐并跳过个人文件，`c zsh,bash` 可一次选择多个具体入口。每次更改都会重新预览 |
| `i vscode`、`i cursor`、`i all` 或 `i off` | 可选的独立 IDE 启动脚本。只写入 `~/.dev-workflows/launchers/`，默认不创建。选 `i off` 移除已登记的启动脚本 |
| `l custom` 或 `l standard` | 针对启用了自定义目录的客户端，选择环境变量指定的位置或标准位置 |

安装按包追加。首次选 `p 4,5` 会显示本次复核 `9/9`、已登记总计 9。全量安装后再选 `p 4,5` 仍会复核 9 项，另保留 3 项，总计 12。未选的包和客户端不会因这次选择而卸载。

### 安装后验证

看到当前终端已启用且没有同名冲突后，切换到其他目录执行。有同名提示或选了 `c 3` 时，直接使用[管理器完整路径](#管理器与命令查找)检查。

```sh
dev-workflows version
```

首行应显示 `dev-workflows 0.1.8`。然后检查已登记范围。

```sh
dev-workflows doctor
```

全包应当每个目标显示 `12/12`。重载 Cursor 窗口，在各客户端打开新会话，按[使用指南](usage.md)检查菜单和实际调用。

**在将来要使用命令的环境中复测**。例如另开一个终端，进入其他目录，执行下方命令。在 IDE 的“进程”任务中把程序填为 `dev-workflows`，将 `doctor` 和 `--check-command` 分别作为两个参数。

```sh
dev-workflows doctor --check-command
```

“当前进程 PATH · 已找到”和“独立子进程 · 通过”表示该环境可以直接启动本版命令。要在结果中标明测试位置，可在命令末尾加 `--environment terminal`、`--environment script`、`--environment ide-terminal` 或 `--environment ide`。安装器不会启动其他窗口、运行个人启动脚本或根据一个环境推断另一个环境。见[脚本和 IDE 验证](usage.md#在终端脚本和-ide-中验证命令)。

**完整路径检查通过，为什么短命令仍然找不到？** 用完整路径运行 `doctor` 会直接打开管理器，检查安装文件和登记。它可以返回 `0`。同样用完整路径运行 `doctor --check-command`，还要验证当前进程能否通过 PATH 找到并启动已登记的命令。如果输出“当前进程 PATH · 未找到”，退出码为 `1`。这种情况下无需重装，按下节启用当前终端后再试。

## 管理器与命令查找

管理器主体只安装在 `~/.dev-workflows/manager/dev-workflows`，Windows 为 `%USERPROFILE%\.dev-workflows\manager\dev-workflows.exe`。不需要进入项目或授予管理员权限。`~/.dev-workflows/bin/` 中的转发程序供临时启用和子进程使用。

**安装不会新建 `~/.local/bin` 或 `~/bin`。** 有些登录配置会在目录出现后自动把它放到 PATH 最前面。为保持原有命令顺序，安装器会检查当前 PATH 和常见个人目录，确认写入前再次核对。通过本页的安装脚本还能识别当前终端的同名别名和函数。安装器无法预知其他机器、容器或任意私人脚本将来的环境。

| 预览中看到的情况 | 安装后怎么用 |
|---|---|
| `~/.local/bin` 或 `~/bin` 已存在、安全且在 PATH | 推荐模式为符合条件的目录各列出一个转发入口。确认后，搜索其中任一目录的新终端、独立脚本和 IDE 可直接调用。Windows 使用原生 `.exe` |
| 列出其他个人目录 | 只有手动选择对应选项才会使用。请确认目标程序也会搜索该目录 |
| 暂无可用命令目录 | 向导预览可新增的登录、交互或系统用户环境入口。安装脚本也会尝试在当前终端 PATH 末尾临时追加 `~/.dev-workflows/bin`，供本终端及子进程使用 |
| 已有别名、函数或其他同名程序 | 新装默认只安装私有管理器和已选技能。原命令继续归原程序使用。可先用 `type -a dev-workflows` 或 `Get-Command dev-workflows -All` 检查来源 |

已有启动文件即使为空也会保留。只有用户确认的 Windows 用户 PATH 追加项会写入注册表。系统 PATH 保持不变。预览、取消、失败和 `c off` 都不会新增临时入口。再次加载会识别当前版本创建的函数，不重复追加。

安装与命令查找分别验证。安装脚本会检查当前入口、登记和子进程版本。Bash 仍记着已删除的转发路径时，加载脚本会检查该条缓存并重新查找。遇到 `command not found` 且没有同名冲突时，可在对应终端加载一次。

**脚本或 IDE 独立启动时**，先在实际任务里运行 `dev-workflows doctor --check-command`。固定 PATH 的脚本不会自动读取终端配置。可以用完整路径调用管理器，或用 `exec --` 启动脚本，只为本次进程补充路径。详见[脚本和 IDE 示例](usage.md#独立脚本和-ide-缺少命令目录时)。

**Zsh 或 Bash**

```sh
source "$HOME/.dev-workflows/shell/activate.sh"
```

**Windows PowerShell 或 PowerShell 7**

```powershell
. "$HOME\.dev-workflows\shell\activate.ps1"
```

已有同名程序、选择了 `c off` 或脚本受限时，直接用完整路径。私有目录本身已在 PATH 且有冲突，或管理器路径已被其他文件占用时，安装会停止。

**macOS 或 Linux**

```sh
"$HOME/.dev-workflows/manager/dev-workflows" doctor
```

**Windows PowerShell 或 PowerShell 7**

```powershell
& "$HOME\.dev-workflows\manager\dev-workflows.exe" doctor
```

### 需要新窗口长期使用时

向导输入 `c` 查看选项。具体入口可以共存，例如已有 `~/bin/dev-workflows` 再加 `c bash`，原脚本仍能使用转发入口。用 `c zsh,bash` 一次选多个，输入 `d` 检查清单，再输入 `y` 确认。**`c 2`、`c auto`、`c off` 是重设操作**，会列出将移除的托管项。普通升级不调整已有选择。

| 向导输入 | 适用范围和写入位置 |
|---|---|
| `c 1` 或 `c recommended` | 检查已有目录，同时根据 PATH 中的 Zsh 和 Bash 预览可新增的交互和登录文件。在有 systemd 的 Linux 预览用户服务入口。在 Windows 预览当前用户 PATH 追加项。已有个人文件会跳过 |
| `c 2` 或 `c temporary` | 只保留启用脚本和专用转发器，移除已登记的其他附加入口。当前终端和继承其环境的程序可用 |
| `c auto` | 恢复保守策略，保留已登记的两个标准个人目录中的转发入口，或优先复用已有的 `~/.local/bin`、其次 `~/bin`。移除其他已登记的附加入口，不新增启动文件 |
| `c local-bin` | 明确申请使用已有且安全的 `~/.local/bin`。该目录须已在 PATH 中 |
| `c tools-bin`、`c scripts-bin`、`c commands` | 分别使用 `~/tools/bin`、`~/scripts/bin`、`~/commands`。仅使用已存在、在 PATH 中且通过归属和目录检查的位置 |
| `c zsh`、`c zsh-login` | 分别创建缺失的 `~/.zshrc` 和 `~/.zprofile`。自定义 `ZDOTDIR` 时保留原设置 |
| `c bash`、`c bash-login` | `c bash` 创建缺失的 `~/.bashrc`，可安全新增登录文件时也创建 `~/.bash_profile`。`c bash-login` 只申请登录入口。已有 `.bash_profile`、`.bash_login` 或 `.profile` 均会阻止新建登录文件，避免遮蔽原有设置 |
| `c pwsh`、`c powershell` | 仅新建缺失的 `~/Documents/PowerShell/Microsoft.PowerShell_profile.ps1` 或 `~/Documents/WindowsPowerShell/Microsoft.PowerShell_profile.ps1`。重定向、启动参数和设备策略可能影响加载 |
| `c environment` | Linux 标准配置目录下新建 `~/.config/environment.d/90-dev-workflows.conf`。重新登录后，只有从相应 [systemd 用户服务](https://www.freedesktop.org/software/systemd/man/latest/environment.d.html)继承环境的进程才可能生效 |
| `c user-path` | Windows 明确选择并确认后，向当前用户 PATH 的末尾追加专用目录。保留原类型、变量和顺序，不写系统 PATH。完全退出并重开目标应用，仍未生效时可注销再登录 |
| `c off` | 保留管理器和所选技能，不创建附加入口，移除已登记且未改动的启用脚本和附加入口 |

**可选的 IDE 启动方式**　推荐模式下输入 `i vscode`、`i cursor` 或 `i all`。确认前查看路径，安装后彻底退出编辑器，再从 `~/.dev-workflows/launchers/` 运行 `VS Code` 或 `Cursor` 脚本。macOS 用 `.command`，Linux 用 `.sh`，Windows 用 `.ps1`。只给本次启动补充 PATH。若编辑器找不到、安装在其他位置或脚本受设备策略限制，请用[完整路径与 `exec --`](usage.md#独立脚本和-ide-缺少命令目录时)。已有 IDE 设置、工作区和原有应用入口均保留。`i off` 只移除托管的 IDE 启动脚本。`c 2` 和 `c 3` 不保留这些脚本。

明确指定的启动文件已被占用时，可以输入 `c 1` 跳过冲突并预览其他可用入口。安装器不会自动把系统目录、项目、虚拟环境或链接目录当成个人命令目录。手动改过托管文件或 Windows 用户 PATH 后，相关操作会停止，避免覆盖个人改动。

例如在新版本解压目录预览追加 Zsh 交互入口。文件已存在时，继续使用原文件和临时启用方式即可。

```sh
./dev-workflows update --command-mode zsh --dry-run
```

确认预览中的文件和回滚快照影响后再执行。

```sh
./dev-workflows update --command-mode zsh
```

只需要管理器时可预览 `./dev-workflows install --manager-only --dry-run`。不需要附加入口时再加 `--command-mode off`。Windows 请把 `./dev-workflows` 换成 `.\dev-workflows.exe`。

## 自定义客户端目录

设置了 `CODEX_HOME` 或 `CLAUDE_CONFIG_DIR` 的新用户，向导会要求明确选择。`l custom` 会在预览中展示目标。命令行在 `setup` 或 `install` 后加 `--profile-mode custom`。`l standard` 或 `--profile-mode standard` 使用标准目录，当前客户端可能不会加载。普通 `install` 延续标准目录默认行为，遇到非标准环境会提示核对。

- Codex 的用户技能仍放在 `~/.agents/skills`，约定、覆盖检查和显式钩子使用选定的 Codex 配置目录。
- Claude Code 的技能和规则分别使用所选配置目录下的 `skills` 和 `rules`。Cursor 不自动复用自定义 Claude 目录下的技能。
- 自定义目录须由环境变量给出绝对路径。它必须是当前用户主目录内已存在的独立目录，不能是链接、项目目录、受保护路径或其他工具目录，两个目录不能重叠。主目录外的配置请单独核对，不会自动写入。
- 绑定后使用原环境运行诊断、升级、恢复和卸载。路径不一致时会停止并提示原位置。若要切换，请先在原环境核对并卸载相应客户端，再重新选择。不会搬迁用户设置。

## 预览和脚本安装

下文维护操作在解压目录运行，Windows PowerShell 把 `./dev-workflows` 换成 `.\dev-workflows.exe`。每个代码块只做一件事。**只想查看影响时，只运行带 `--dry-run` 的命令。** 交互终端里的写入命令还会显示变更并要求确认，`--yes` 跳过确认。管道、重定向和 `--json` 延用非交互行为，自动化应明确区分预览与执行。

脚本方式的 `setup --yes`、`setup --dry-run` 和普通 `install` 在新装时默认采用 `auto`。希望与首次交互安装使用同一策略时，预览和执行都加 `--command-mode recommended`。预览和执行应使用相同的账户、PATH 和客户端选择。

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

支持从 0.1.0 至 0.1.7 的已识别版本升级。保留原安装，在 **0.1.8 解压目录**先核对程序版本。

```sh
./dev-workflows version
```

只预览升级。

```sh
./dev-workflows update --version 0.1.8 --dry-run
```

确认版本、联动包与快照提示后，单独运行升级。

```sh
./dev-workflows update --version 0.1.8
```

**先核对原路径的用途。** 0.1.0 至 0.1.2 首次升级会新增私有管理器。0.1.3 至 0.1.7 的已登记管理器在版本、平台、内容和权限核对通过且无冲突时，会在 `~/.local/bin/dev-workflows` 保留兼容转发入口，Windows 带 `.exe`。旧脚本可继续使用原完整路径。已有 `off` 偏好仍不加载启动脚本。选中 Codex 一并升级时，受管的 SessionStart 钩子会改用私有路径。只升级其他客户端时，旧钩子仍依赖兼容入口。

**有同名冲突时，默认停止迁移。** 保留旧安装，先确认哪些脚本还依赖原路径。只有决定撤下已登记的旧入口时才预览下面的方案。它也会停用托管的终端和 IDE 入口。不要手动删除他人的同名文件。

```sh
./dev-workflows update --command-mode off --dry-run
```

确认清单后，去掉 `--dry-run` 再执行，并将原有脚本改用私有管理器完整路径。仍有同名冲突时，恢复旧入口的回滚会停止。手工改过托管文件、权限异常或自编译版本无法核实时，请保留现场并用原版程序检查。

希望同时补上新窗口入口时，在上述预览和执行命令中都加入 `--command-mode recommended`。若已经升级，可以单独预览 `./dev-workflows update --command-mode recommended --dry-run`。后续发生变更的 `update` 会替换上一份回滚快照。

升级不会自动下载，默认保留已有能力包、协作约定和入口偏好。升级或回滚后请新开终端，按[命令查找说明](#管理器与命令查找)复测，旧窗口可能保留原版函数。若提示操作中断，请先用执行该次操作的程序检查 `recover --dry-run`。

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

- 卸载或停用预览只显示将执行的操作。取消后现有入口保持不变。确认并成功执行后才会显示“附加命令入口已停用”。遇到错误请用完整路径运行 `doctor` 核实。
- `~/.dev-workflows/previous.json` 保留最近一次有实际变化的 `update` 或 `optimize` 快照。重复执行且内容一致时保留快照。下一次有效升级或整理会替换快照，成功回滚或执行有变更的 `setup`、`install`、`uninstall` 会清除它。先核对预览的提示。
- 从其他窗口卸载后，已经打开的终端首次调用临时函数会提示入口已移除，返回 `127` 并清理该函数。若 PATH 仍是启用时的值，会一并撤回临时追加。之后手动修改过的 PATH 会保留。其他子进程已继承的环境可随窗口关闭自然结束。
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
