# 参与 dev-workflows

欢迎提交复现步骤、文档修正、客户端兼容性改进和测试。初次使用请先看[安装指南](docs/quickstart.md)和[调用示例](docs/usage.md)。

## 报告问题

在 [Issues](https://github.com/Pickbiter/dev-workflows/issues) 中写明操作系统和架构、管理器版本、客户端版本、安装范围、最小复现步骤、预期结果和实际结果。请区分安装失败、菜单未发现、自动选择有偏差、技能执行不符合预期这几种现象。

可以附脱敏后的 `version`、`doctor` 或 `--dry-run` 输出。分享前请删去本机用户名、绝对路径、客户数据和内部地址。请勿粘贴令牌、账号配置、真实业务工单或完整会话记录。

## 从源码开始

准备 Go 1.25 或更高版本、Python 3.10 或更高版本和 Git。Python 脚本仅用标准库。Fork 仓库后从最新的 `main` 创建分支，在仓库根目录运行以下命令。

```sh
go mod download
go mod verify
go build -trimpath -buildvcs=false -o bin/ ./cmd/dev-workflows
./bin/dev-workflows list
```

首次运行需要下载或预先缓存 `go.mod` 和 `go.sum` 固定的依赖。技能正文编译到程序内，改动后请重新构建。验证安装行为时优先使用下方隔离脚本，常规 `install` 会写入当前用户的工具目录。

## 项目结构

| 位置 | 用途 |
|---|---|
| [skills](skills/) | 一项能力一个 `SKILL.md`。目录名与 `name` 一致。清单维护分包、名称、权限提示、菜单和示例 |
| [cmd/dev-workflows](cmd/dev-workflows/) · [internal/cli](internal/cli/) | 可执行入口、参数、文本和 JSON 输出 |
| [internal/adapters](internal/adapters/) · [internal/install](internal/install/) | 本地发现、来源复用、预检、登记、独占写入和回滚 |
| [tests/routing.json](tests/routing.json) · [examples/request-248](examples/request-248/) | 12 组选择与边界样本，以及可复制的服务开发练习 |
| [tests/behavior.json](tests/behavior.json) · [tests/check_behavior.py](tests/check_behavior.py) | 17 个自然语言样本，核对实际技能读取、操作范围与输出约束 |
| [scripts](scripts/) · [tests](tests/) | 临时目录安装、原生发现验证、发布构建和业务验收脚本 |

## 本地检查

```sh
go test -count=1 -cover ./...
go vet ./...
python3 -B -m unittest discover -s tests -v
python3 -B -m unittest discover -s examples/request-248 -v
python3 -B scripts/verify-clients.py
```

`verify-clients.py` 使用上一步生成的程序，在临时用户目录验证三种客户端的安装文件。示例工程刻意保留待实现的工单。请在[独立副本](docs/usage.md#用工单-248-练习一次真实开发)上试做，保留原始练习供其他人使用。

以下验证按改动范围和可用环境选择。

- Go 的并发或写入逻辑有改动时，在支持竞态检测的系统上运行 `go test -race ./...`，需要本机 C 编译器。
- 改动技能的内容或分包时，同步维护 [catalog.json](skills/catalog.json)、[选择样本](tests/routing.json)和[行为样本](tests/behavior.json)。用独立新会话复验有代表性的请求，记录实际加载的技能和工具调用。
- 原生客户端验证需要显式指定本机 CLI 路径。`scripts/verify-guidance.py` 在本地回环接口检查约定是否加载，详见[验收记录](docs/acceptance.md)。
- macOS 可选运行 `python3 -B scripts/verify-vscode.py --app "/Applications/Visual Studio Code.app/Contents/MacOS/Code"`。复验 Cursor 时，将 `--app` 的参数替换为 `"/Applications/Cursor.app/Contents/MacOS/Cursor"`。脚本从已校验的本机 ZIP 安装，依次打开七个隔离的测试窗口，覆盖推荐安装后的独立启动、继承临时 PATH、已有 `~/.local/bin`、已有 `~/bin` 后新增 Bash、`exec --` 启动、独立启动脚本和缺少入口的场景。可用场景分别检查扩展宿主、集成终端及进程任务。每次使用独立数据、扩展目录和空项目，验证后卸载并退出测试实例。
- 升级测试 `python3 -B scripts/verify-lifecycle.py` 需要先在 `dist/0.1.0`、`dist/0.1.1`、`dist/0.1.2`、`dist/0.1.3`、`dist/0.1.4`、`dist/0.1.5`、`dist/0.1.6` 和 `dist/0.1.7` 准备本机平台的原始试点 ZIP 和校验文件。这些旧包不随源码提供。缺少旧包时请注明未验证范围。

## 提交改动

每个 Pull Request 尽量围绕一个问题。说明使用场景、变更范围、执行过的命令、结果和仍需验证的平台。修复缺陷时请提供能复现问题的测试，用户可见行为有变化时同步更新文档。请勿提交本地安装状态、构建产物或个人客户端配置。

## 构建分发包

先准备依赖和包含许可文件的 Go 工具链，再运行 `python3 -B scripts/build-release.py`。脚本使用本机工具链，离线执行 Go 测试、`go vet` 和 Python 回归，生成 `dist/<版本>/` 下六个 ZIP 与 `SHA256SUMS`。每个 ZIP 使用与包同名的顶层文件夹，包含独立程序、指南、清单、项目许可证以及 Go 和 YAML 依赖的许可声明。脚本只生成本地文件。

`scripts/release_assets.py` 统一维护仓库地址和平台清单，从 `skills/catalog.json` 读取版本号。构建会检查当前文档链接和归档内容。macOS 和 Linux 包包含 Zsh、Bash 安装入口，Windows 包包含 PowerShell 脚本，macOS 包另有 Finder 启动脚本，各平台均附带工单练习。构建后运行 `python3 -B scripts/verify-release.py` 可离线复核六个 ZIP、实际架构、文件清单、权限、文档和 SHA-256。运行 `python3 -B scripts/verify-setup.py` 会从本机平台 ZIP 在临时用户目录演练向导、取消、安装、已有设置保护、当前终端与新终端的命令查找、同名冲突保护与卸载。**发布完成后**再运行 `python3 -B scripts/verify-release.py --online`，匿名访问标签页并比对七个公开文件，脚本不会上传内容。

发布新版本时请核对清单、[历史发布摘要](internal/install/history.json)、兼容性、文档中的下载链接和[变更记录](CHANGELOG.md)。使用新版本号发布变更，保留已发布版本的内容与校验值。

## 接口依据

技能文件采用 [Agent Skills 规范](https://agentskills.io/specification) 的精简字段，英文名称用动作和对象，菜单展示中文。显式调用及目录分别参见 [Codex 技能指南](https://learn.chatgpt.com/docs/build-skills)、[Claude Code 技能指南](https://code.claude.com/docs/en/skills) 和 [Cursor 技能指南](https://cursor.com/docs/context/skills)。共享目录复用、能力包和六种测试状态由本项目约定。

协作约定的加载机制参见 [Codex AGENTS.md](https://developers.openai.com/codex/guides/agents-md/)、[Codex Hooks](https://developers.openai.com/codex/hooks/)、[Claude Code 用户级规则](https://code.claude.com/docs/en/memory#user-level-rules)、[Cursor 本地插件](https://cursor.com/docs/plugins)和[插件规则目录](https://cursor.com/docs/reference/plugins)。
