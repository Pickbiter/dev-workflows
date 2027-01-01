# 命令与安装规则

在解压目录运行 `./dev-workflows <命令>`（PowerShell 用 `.\dev-workflows.exe <命令>`）。通过 `source ./setup.zsh`、`source ./setup.bash` 或 PowerShell 的 `. .\setup.ps1` 成功安装并启用后，可直接运行 `dev-workflows <命令>`。操作示例见随包的安装指南或[在线版](https://github.com/Pickbiter/dev-workflows/blob/main/docs/quickstart.md)。

| 命令 | 行为 |
|---|---|
| `list [--pack 名称]` | 列出当前程序内置的可安装技能。JSON 另含计划项。按包查看时只列该包 |
| `setup [--tool 工具] [--pack 名称]` | 向导推荐全包，确认后按选择复核。`--dry-run` 只预览，`--yes` 免交互执行，两者互斥 |
| `install [--tool 工具] [--pack 名称]` | 新增管理器和选定技能，默认安装基础包。`--manager-only` 仅安装管理器 |
| `update [--version 0.1.8] [--tool 工具] [--pack 名称]` | 使用当前发布包升级所选的已登记内容。同时更新共用同一份文件的登记 |
| `optimize [--pack 名称]` | 显式整理已登记且同版本的 Cursor 独立副本，优先复用 Codex，其次 Claude Code |
| `rollback` | 撤销最近一次有效升级或整理。还原之前的版本、登记、管理器和约定 |
| `recover` | 中断时检查持久日志，恢复到操作开始前 |
| `uninstall [--tool 工具] [--pack 名称]` | 删除可确认归属的文件。未指定范围时卸载全部，移除最后一个工具时一并移除管理器 |
| `exec -- 程序 [参数...]` | 只在本次进程中补充已核验的命令目录，原样转交参数和标准输入输出，透传程序的正常退出码 |
| `guidance` | 打印内置的协作约定 |
| `doctor [--tool 工具] [--pack 名称] [--check-command]` | 只读核对安装来源、登记、兼容目录、已知同名入口和内容差异。默认优先检查有登记的客户端 |
| `version` 或 `--version` | 显示程序版本及各工具、能力包的登记版本 |

## 写入与复核

- 所有写入命令支持 `--scope user`、`--dry-run` 和 `--yes`。预览与确认共用同一套检查。预览只读，不能与 `--yes` 同用。交互终端的普通写入会等待确认，直接回车或结束输入取消。`--yes`、非交互脚本或 `--json` 沿用直接执行方式。`setup` 默认始终走向导，`setup --json` 必须与 `--dry-run` 或 `--yes` 配合。
- 退出码 `0` 表示成功或交互取消，`1` 表示缺失、冲突或环境异常，`2` 表示参数错误。JSON 的 `applied` 表示已经执行并可能无须变更。`doctor` 的 `status` 可为 `not-installed`、`installed`、`outdated`、`incomplete`、`conflict`、`interrupted`。已核验的旧版可返回 `0`，同时提示升级。
- `verification` 按客户端分列 `verifiedSkills` 和 `expectedSkills`，`registeredSkills` 是已登记总数，`preservedSkills` 是未选保留数，`addedSkills` 和 `updatedSkills` 记录安装时的新增、更新。共享同一份文件的两个客户端各自计算。`runtime` 为 `unverified` 表示还要在客户端验证加载和实际调用。

## 目标与权限

- `setup`、`install` 和 `update` 接受 `--guidance auto|keep|required|off`。新客户端默认 `auto`，已登记的保留原选择。`keep` 跳过新增且保留已有约定，`required` 需要所选入口全部可用，`off` 仅移除未被改动的托管约定。`--codex-hook` 需手动审阅信任，不能与 `keep` 或 `off` 同时用。
- `setup`、`install`、`update` 支持 `--command-mode`。首次向导默认预览 `recommended`。无交互的新安装默认 `auto`。再次安装和升级省略时保留原偏好。具体入口可重复指定或逗号分隔。
- `--tool` 可重复。`codex`、`claude-code` 或 `cursor` 表示手动选择。`all` 对安装表示按程序线索自动选，等同于 `t auto`。`t all` 手动全选。`clients[].confidence` 分为 `strong`（找到程序）、`weak`（只有目录）、`none`（没有线索）。默认诊断、升级和卸载依据已登记范围。
- `setup` 和 `install` 可用 `--profile-mode custom` 选定 `CODEX_HOME` 或 `CLAUDE_CONFIG_DIR`，也可用 `standard` 明确使用标准目录。仅支持主目录内已存在、无符号链接且独立的个人配置目录。`plan.profiles` 记录所绑定的相对路径。环境不一致时不会改写文件。Codex 用户技能路径不随约定目录移动。Claude Code 技能和规则均在选定目录下。Cursor 不复用自定义 Claude 目录。
- `--pack` 可重复，安装和诊断都会包含 `core`。多次安装按包追加，计划项不能安装。

## 命令入口与诊断

管理器固定在 `~/.dev-workflows/manager/dev-workflows`，Windows 带 `.exe`。首次交互式 `setup` 推荐 `recommended`。`install`、`setup --yes` 和 `setup --dry-run` 新装默认采用 `auto`。已登记的安装默认沿用原选择。使用相同的显式选项可让自动化脚本预览和执行同一方案。

| `--command-mode` | 行为 |
|---|---|
| `recommended` | 保留原登记。对已存在、安全且在当前 PATH 的 `~/.local/bin` 和 `~/bin` 分别申请转发入口。同时检查可新增的交互与登录文件、Linux 用户服务入口。Windows 在没有合适的转发目录时可确认追加用户 PATH |
| `temporary` | 只保留专用目录和启用脚本，移除其他已登记入口 |
| `auto` | 重设为标准个人目录中的登记。已有登记时保留，否则在两个目录中优先使用 `~/.local/bin`。不会新建通用命令目录或启动文件 |
| `local-bin` | 申请使用已有且可核验的 `~/.local/bin`，须在当前 PATH 中 |
| `tools-bin`、`scripts-bin`、`commands` | 明确选择已有的 `~/tools/bin`、`~/scripts/bin`、`~/commands`。只接受在 PATH 中、通过检查的个人目录 |
| `zsh`、`zsh-login` | 分别申请新建 `.zshrc` 和 `.zprofile`，保留非标准 `ZDOTDIR` |
| `bash`、`bash-login` | `bash` 申请 `.bashrc` 并在安全时补建 `.bash_profile`。`bash-login` 单独申请登录文件。存在任一 Bash 登录文件时不新建 |
| `pwsh`、`powershell` | Windows 新建缺失的 PowerShell 7 或 Windows PowerShell 控制台 Profile |
| `environment` | Linux 新建标准的 `~/.config/environment.d/90-dev-workflows.conf`。仅适用于相应的 systemd 用户服务环境 |
| `user-path` | Windows 追加专用目录到用户 PATH，保留原始顺序、类型和变量。系统 PATH 不变 |
| `off` | 停用附加入口、专用转发目录中的托管文件和启用脚本，保留管理器 |

`--command-mode zsh,bash` 与 `--command-mode zsh --command-mode bash` 等价，均保留已有的转发入口。`recommended`、`temporary`、`auto` 和 `off` 须单独使用。`plan.manager.entries` 按项列出模式、路径和操作。`notices` 说明跳过原因，`plan.userPath` 单列 Windows 用户 PATH 变更。没有同名冲突时，除 `off` 外均提供 `~/.dev-workflows/shell/activate.sh` 或 `activate.ps1` 和 `~/.dev-workflows/bin` 内的转发程序。需要时通过安装脚本或启用脚本把专用目录临时追加到当前终端 PATH。独立执行程序无法改变父进程环境。已有启动文件不会被覆盖。用户 PATH 的追加或移除始终需要交互确认或显式 `--yes`，包括切换入口、回滚和卸载。若原值已被另行编辑，操作会停止。

`--ide-launcher vscode|cursor|all|off` 用于 `setup`、`install`、`update`。独立启动脚本放在 `~/.dev-workflows/launchers/`。指定时重设 IDE 选择，省略时默认沿用。`temporary`、`off` 和 `auto` 会清理此前的 IDE 入口。新建 IDE 启动脚本需要无冲突的可用命令入口，不能与 `temporary` 或 `off` 一起申请。

新装发现同名程序、链接或安装脚本报告别名、函数冲突时，默认仅安装私有管理器与所选技能。`plan.manager.commandConflict` 说明原因。明确要求创建冲突入口时停止。0.1.3 至 0.1.7 已登记的旧管理器会在无冲突时转换为兼容入口，原 `off` 用户保留原完整路径。撤下旧入口前请按安装指南中“升级已有安装”的步骤核对影响。

`plan.manager.entryState` 描述停用状态。`disable-planned` 表示待执行，`disabled` 表示没有启用附加入口，`disable-failed` 表示执行未完成，`compat` 表示仅保留旧管理器兼容入口。脚本还应检查退出码、`dryRun` 和 `applied`。交互取消后不写文件。

`doctor --json` 的 `commandAccess.lookup` 报告当前进程的命令查找结果，可能为 `available`、`missing`、`conflict` 或 `unverified`。`path` 是已确认入口相对主目录的位置。默认只检查文件，`childProcess` 为 `not-run`。额外加 `--check-command` 会在验证入口归属和版本后，启动独立子进程执行 `version --json`。结果为 `passed` 或 `failed`，无法核实来源时不启动。要求检查但未通过会返回非零退出码，已安装文件仍可能为 `installed`。`privateOnly` 为真时请使用管理器完整路径。`startup` 和 `ideLaunchers` 只列已核验的登记。`doctor --check-command --environment terminal|script|ide-terminal|ide` 的四个选项依次对应 `newTerminal`、`script`、`ideTerminal`、`ide`。仅在实际运行检查的位置选择其一，记录本次 `passed` 或 `failed`。其他位置仍为 `unverified`。

安装脚本通过 `doctor --check-command --shell-path 路径` 核对外部命令的实际解析位置。给出的路径只参与比对，不用于直接启动程序。Bash 遇到指向已删除托管入口的缓存时会单独清除该条缓存。

独立任务示例见[脚本与 IDE](usage.md#独立脚本和-ide-缺少命令目录时)。`exec --` 不解析命令字符串。参数按位置转发给指定程序，程序自身的 `--json` 等选项不会被管理器消费。为防止覆盖或误用其他命令，遇到来源冲突、目录内容异常或版本不一致会停止。管理器不会修改父进程和持久环境，也不限制被启动程序自身的权限。

## 来源与冲突检查

- Codex 在 `~/.agents/skills` 使用原文和生成的 `agents/openai.yaml`。Claude Code 使用 `~/.claude/skills`。Cursor 独立使用 `~/.cursor/skills`，同版同包可复用前两者，优先 Codex。不会为同一客户端重复生成命令文件。实际可见范围受兼容目录影响，工具参数选择的是写入目标，无法隔离其他客户端对共享目录的读取。
- 每个工具和包单独登记在 `~/.dev-workflows/installs/<tool>/<pack>.json`。目标路径由内置清单重建，旧版本依据[历史发布摘要](https://github.com/Pickbiter/dev-workflows/blob/v0.1.8/internal/install/history.json)核对。只替换或删除有登记且内容未变的文件，不接管同名目录，不沿符号链接写入。写入中断后用 `doctor` 和 `recover --dry-run` 检查。没有覆盖开关。
- 同名检查覆盖所选工具的标准和兼容用户目录。按 `SKILL.md` 顶层 YAML 的 `name` 识别嵌套和别名入口，名称缺省时取技能目录名。描述含未加引号的冒号、结束标记含缩进时，也会尝试按客户端可见的名称检查。只解析开头的元数据，超过 256 KiB 或不可读时阻断核查。创建文件后再次检查入口和内容。
- 只读检查技能目录中的可见目录链接，目标须在当前用户主目录内。即使目标目录以 `.` 开头，也会按可见入口核对。跳过普通隐藏子目录、文件链接、循环或失效的链接，以及指向主目录外的链接。通过这些路径加载的额外入口需要手工核对。
- Cursor 共享包额外记录 `~/.dev-workflows/shared/cursor/<pack>.json`。默认 `doctor` 检查每个共享包的两份记录，缺任一份都会返回非零退出码。另一份与来源文件核验无误后，可以显式重新安装该包来补齐登记。只在其他工具安装的包不会被默认当作 Cursor 已选装。
- 命令只管理当前用户的本地安装。不重写 `AGENTS.md`、`CLAUDE.md` 或业务配置。普通 `doctor` 不启动外部程序，也不读取登录凭据。它不能证明项目内的同名覆盖、策略开关、远程工作区、真实自动选择或模型行为。
