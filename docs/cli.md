# 命令与安装规则

在解压目录运行 `./dev-workflows <命令>`（PowerShell 用 `.\dev-workflows.exe <命令>`）。安装并配置好 `PATH` 后，可直接运行 `dev-workflows <命令>`。操作示例见随包的安装指南或[在线版](https://github.com/Pickbiter/dev-workflows/blob/main/docs/quickstart.md)。

| 命令 | 行为 |
|---|---|
| `list [--pack 名称]` | 列出当前程序内置的可安装技能。JSON 另含计划项。按包查看时只列该包 |
| `setup [--tool 工具] [--pack 名称]` | 向导推荐全包，确认后按选择复核。`--dry-run` 只预览，`--yes` 免交互执行，两者互斥 |
| `install [--tool 工具] [--pack 名称]` | 新增管理器和选定技能，默认安装基础包。`--manager-only` 仅安装管理器 |
| `update [--version 0.1.4] [--tool 工具] [--pack 名称]` | 使用当前发布包升级所选的已登记内容。同时更新共用同一份文件的登记 |
| `optimize [--pack 名称]` | 显式整理已登记且同版本的 Cursor 独立副本，优先复用 Codex，其次 Claude Code |
| `rollback` | 撤销最近一次有效升级或整理。还原之前的版本、登记、管理器和约定 |
| `recover` | 中断时检查持久日志，恢复到操作开始前 |
| `uninstall [--tool 工具] [--pack 名称]` | 删除可确认归属的文件。未指定范围时卸载全部，移除最后一个工具时一并移除管理器 |
| `guidance` | 打印内置的协作约定 |
| `doctor [--tool 工具] [--pack 名称]` | 只读核对安装来源、登记、兼容目录、已知同名入口和内容差异。默认优先检查有登记的客户端 |
| `version` 或 `--version` | 显示程序版本及各工具、能力包的登记版本 |

- 所有命令支持 `--json`。`setup --json` 须同时选 `--dry-run` 或 `--yes`。交互式取消返回 0，未写入。安装成功时 `verification` 按工具给出 `verifiedSkills`、`expectedSkills`、`guidance` 与 `runtime`。`runtime: unverified` 表示尚未核对客户端加载。退出码 `0` 为成功，`1` 为缺失、冲突或环境异常，`2` 为用法错误。所有写入命令支持 `--scope user` 和 `--dry-run`。预览与实际操作使用同一套预检。

## 目标与权限

- `setup`、`install` 和 `update` 的 `--guidance` 可选 `auto`、`required` 或 `off`。默认仅对首次安装的客户端使用 `auto`。`required` 要求所有指定入口能安全写入，`off` 仅停用本工具管理的约定。已有 Codex 全局指令时可显式选择 `--codex-hook`，需自行在客户端审阅。
- 管理器位于 `~/.local/bin/dev-workflows`，Windows 文件名带 `.exe`。`setup`、`install`、`update` 支持 `--command-mode auto|off|zsh|bash|pwsh|powershell`。首次默认只考虑已有 PATH 下的安全 `~/bin` 转发入口。`off` 停用附加入口。选定终端时仅创建缺失的对应启动文件。不会修改 PATH 或已有启动文件。
- `--tool` 可以重复指定 `codex`、`claude-code`、`cursor`。`all` 依据 PATH、已知目录和本地登记探测，可显式指定尚未检测到的工具。向导 `t auto` 表示自动检测，`t all` 强制选中三个工具。只探测标准本地路径。客户端安装线索不保证菜单可用。
- `--pack` 可重复，安装和诊断都会包含 `core`。多次安装按包追加，已经核对的内容不变。计划项不能安装。

## 来源与冲突检查

- Codex 在 `~/.agents/skills` 使用原文和生成的 `agents/openai.yaml`。Claude Code 使用 `~/.claude/skills`。Cursor 独立使用 `~/.cursor/skills`，同版同包可复用前两者，优先 Codex。不会为同一客户端重复生成命令文件。实际可见范围受兼容目录影响，工具参数选择的是写入目标，无法隔离其他客户端对共享目录的读取。
- 每个工具和包单独登记在 `~/.dev-workflows/installs/<tool>/<pack>.json`。目标路径由内置清单重建，旧版本依据[历史发布摘要](https://github.com/Pickbiter/dev-workflows/blob/v0.1.4/internal/install/history.json)核对。只替换或删除有登记且内容未变的文件，不接管同名目录，不沿符号链接写入。写入中断后用 `doctor` 和 `recover --dry-run` 检查。没有覆盖开关。
- 同名检查覆盖所选工具的标准和兼容用户目录。按 `SKILL.md` 顶层 YAML 的 `name` 识别嵌套和别名入口，名称缺省时取技能目录名。描述含未加引号的冒号、结束标记含缩进时，也会尝试按客户端可见的名称检查。只解析开头的元数据，超过 256 KiB 或不可读时阻断核查。创建文件后再次检查入口和内容。
- 只读检查技能目录中的可见目录链接，目标须在当前用户主目录内。即使目标目录以 `.` 开头，也会按可见入口核对。跳过普通隐藏子目录、文件链接、循环或失效的链接，以及指向主目录外的链接。通过这些路径加载的额外入口需要手工核对。
- Cursor 共享包额外记录 `~/.dev-workflows/shared/cursor/<pack>.json`。默认 `doctor` 检查每个共享包的两份记录，缺任一份都会返回非零退出码。另一份与来源文件核验无误后，可以显式重新安装该包来补齐登记。只在其他工具安装的包不会被默认当作 Cursor 已选装。
- 命令只管理当前用户的**标准本地目录**。不重写 `AGENTS.md`、`CLAUDE.md` 或业务配置。`doctor` 不启动外部程序，也不读取登录凭据。它不能证明项目内的同名覆盖、策略开关、远程工作区、真实自动选择或模型行为。
