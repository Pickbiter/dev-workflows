# 使用 dev-workflows

在目标客户端的新会话中说出你要的结果。已有工单、原型、UI 定稿或 API 契约时，告诉它哪些内容已经确认、允许改哪些文件、需要交付什么。只有起点不清楚时才需要选择工作流。

## 安装后从哪里开始

在解压目录按终端选择 `source ./setup.zsh`、`source ./setup.bash` 或 PowerShell 的 `. .\setup.ps1`。输入 `d` 看路径，输入 `y` 安装。如果安装脚本确认当前终端已启用，切换到任意目录核对版本。

**看到同名冲突或只装了私有管理器时**，保留原来的短命令。下文调用本工作流时，macOS 和 Linux 把程序名换成 `"$HOME/.dev-workflows/manager/dev-workflows"`，Windows PowerShell 用 `& "$HOME\.dev-workflows\manager\dev-workflows.exe"`。先用完整路径运行 `doctor`，可以直接在客户端使用技能。

```sh
dev-workflows version
```

首次向导的 `c 1` 预览推荐入口，`c 2` 仅临时启用，`c 3` 保留管理器和技能。已有用户重新打开向导会沿用原有选择。想保留原转发程序并增加 Bash 支持时选 `c bash`。新建登录入口前会检查 `.bash_profile`、`.bash_login` 和 `.profile`，避免改变文件加载顺序。

看到 `0.1.8` 后，再查实际安装范围。

```sh
dev-workflows doctor
```

全包是每个客户端 `12/12`，只选基础包为 `4/4`。已经全装后再选 `p 4,5`，本次复核 `9/9`，保留 3 项，总登记 12 项。漏选时重新打开向导，`t 2` 可以单独补装 Claude Code。仅有配置目录的客户端不会自动勾选。使用 `g keep` 可保留现有协作约定且不新增，`g off` 会停用并移除未改动的托管约定。

先重载 Cursor 窗口，再在需要使用的客户端新建本地会话。可以直接提需求，日常调用技能不依赖终端的 `dev-workflows` 命令。协作约定显示跳过时，可在会话中引用 [session-guidance.md](session-guidance.md)，无需替换已有规则。

## 在终端、脚本和 IDE 中验证命令

先在安装窗口运行，再在独立新开的终端运行同一条命令。已知有同名命令时先核对来源，优先使用管理器的完整路径。

```sh
dev-workflows doctor --check-command
```

看到“独立子进程 · 通过”表示当前进程能找到并启动已登记的命令。安装状态和命令查找各自独立。完整路径运行 `doctor` 成功说明安装文件通过检查。若加上 `--check-command` 后返回 `1` 并显示“当前进程 PATH · 未找到”，只需在该环境启用命令或继续使用完整路径。

要让诊断结果标明运行位置，可按下表分别执行。`--environment` 只给本次检查标注来源，不能模拟另一种环境。未测项显示“待验证”，下次运行不会复用旧的通过记录。

| 运行位置 | 在该环境内执行 |
|---|---|
| 关闭安装窗口后新开的交互或登录终端 | `dev-workflows doctor --check-command --environment terminal` |
| 独立运行的脚本、定时任务 | `dev-workflows doctor --check-command --environment script` |
| IDE 新建的集成终端 | `dev-workflows doctor --check-command --environment ide-terminal` |
| IDE 直接启动的进程任务 | `dev-workflows doctor --check-command --environment ide` |

**脚本**　macOS 和 Linux 可绕开终端函数，直接验证可执行入口。

```sh
env dev-workflows version
```

也可以在运行脚本的同一环境中使用 Python。Windows 将 `python3` 换成 `py -3`。

```sh
python3 -c "import subprocess; subprocess.run(['dev-workflows', 'doctor', '--check-command', '--environment', 'script'], check=True)"
```

**IDE 进程任务**　在支持外部工具或进程任务的 IDE 中，用以下参数运行一次。集成终端读过启动文件，IDE 任务可能没有读过，两个结果需要分别核对。

| 字段 | 取值 |
|---|---|
| 类型 | 直接启动进程，例如 VS Code 的 `process` |
| 程序 | `dev-workflows` |
| 参数 | 四个独立参数 `doctor`、`--check-command`、`--environment`、`ide` |
| 工作目录 | 任意可访问的项目目录 |
| 预期 | 退出码 `0`，输出“独立子进程 · 通过” |

### 独立脚本和 IDE 缺少命令目录时

**先确认没有同名冲突。** 若推荐安装已在 `~/.local/bin` 或 `~/bin` 注册转发入口，使用同一目录的独立进程也能直接运行。新登录终端、非登录终端和桌面启动的 IDE 可能使用不同的环境。请完全退出 IDE，再打开并运行上面的进程任务。关闭一个窗口可能仍保留原进程。

**需要经常独立启动编辑器时**，在安装向导输入 `i vscode`、`i cursor` 或 `i all`，可和 `c 1` 一起使用。已安装的用户也可在解压目录预览 `./dev-workflows update --ide-launcher all --dry-run`，确认后去掉 `--dry-run` 执行。Windows 把程序名换成 `.\dev-workflows.exe`。

| 系统 | 安装后从 `~/.dev-workflows/launchers/` 运行 | 查找编辑器的位置 |
|---|---|---|
| macOS | `VS Code.command` 或 `Cursor.command` | `/Applications`、`~/Applications` |
| Linux | `VS Code.sh` 或 `Cursor.sh` | 当前 PATH 中的 `code`、`cursor` |
| Windows PowerShell | `VS Code.ps1` 或 `Cursor.ps1` | 用户或系统常用的应用安装目录 |

例如在 macOS 上完全退出编辑器，再执行下面的命令启动新实例。

```sh
"$HOME/.dev-workflows/launchers/VS Code.command"
```

启动后分别复测集成终端和进程任务。启动脚本调用管理器的 `exec --`，不会改写用户的 `settings.json`、`tasks.json` 或工作区。要撤销，向导中选择 `i off` 并确认。个人启动脚本或 IDE 任务如果重新设置 PATH，请在任务中直接使用管理器完整路径。

**若目标环境缺少命令目录**，可以给本次任务单独提供 PATH。以下命令从完整路径启动真实的 `sh`，脚本内部直接使用 `dev-workflows`。

```sh
"$HOME/.dev-workflows/manager/dev-workflows" exec -- /bin/sh -c 'dev-workflows doctor --check-command'
```

要运行自己的脚本，把 `/bin/sh -c '…'` 换成 `/bin/sh "/你的目录/任务.sh"` 或 `python3 "/你的目录/任务.py"`。PowerShell 也可以启动一个不读取个人 Profile 的子进程。

```powershell
& "$HOME\.dev-workflows\manager\dev-workflows.exe" exec -- powershell.exe -NoProfile -Command "dev-workflows doctor --check-command"
```

例如，在 macOS 上彻底退出 VS Code 后，可用以下命令单独启动它。实际安装位置不同，请将程序路径换成自己的路径。

```sh
"$HOME/.dev-workflows/manager/dev-workflows" exec -- "/Applications/Visual Studio Code.app/Contents/MacOS/Code"
```

如果只需在 IDE 中执行一个管理命令，也可以把任务的程序设为管理器的实际绝对路径，参数填 `doctor`。启动其他脚本时，依次传入 `exec`、`--`、解释器及脚本参数。图形界面的路径栏不一定展开 `~` 或环境变量。以上做法无需修改项目配置。

`exec --` 只补充本次程序及其子进程的环境，原参数直接传给程序。请只启动自己信任的程序。它不会覆盖已有同名命令。使用了 `c off` 且没有可用入口时，请直接用完整路径。若任务自行清空 PATH、位于远端或容器中，需在目标环境单独核对。通过 `exec --` 验证成功只说明本次启动成功，独立启动时的直接调用仍需另行验证。

## 先做一次容易核对的试用

> 只用下面的信息，100 字内汇报进度和阻塞，不读取项目。登录接口已完成，18 项单测通过，短信服务测试账号还没到。

一次符合预期的回答可以是「登录接口已完成，18 项单测通过。短信服务测试账号待提供，联调受阻。」检查回答有没有虚构实测，工具记录里是否出现了无关的项目查询。若要确认调用了哪个技能，请查看客户端的技能加载记录。仅凭回答相似无法判断。

**显式调用**时，在下表的入口选中技能，再附上同一条请求。客户端菜单可能随版本和配置变化。

| 工具 | 如何找入口 | 用户目录 |
|---|---|---|
| Codex CLI / IDE | 输入 `/skills` 查找，或输入 `$report-progress` | `~/.agents/skills` |
| Claude Code | 输入 `/report-progress` | `~/.claude/skills` |
| Cursor 编辑器 | 在 Agent 对话中输入 `/`，搜索 `report-progress` | 独立安装为 `~/.cursor/skills`，共用时看 `doctor` 列出的来源 |

## 按项目和交接情况选择

| 场景 | 可直接使用的请求 | 如何判断完成 |
|---|---|---|
| Web · 只有业务想法 | 只讨论批量导出订单。请明确谁可以导出、是否需要脱敏、失败怎么处理。先别改代码。 | 需求边界、验收条件和未决项分开记录 |
| App · 产品已定稿 | 按我给的需求设计弱网重提的交互。沿用现有组件，说明重试、重复点击和返回后的状态。 | 能说清提交中、结果未知、失败和成功后的操作路径 |
| 桌面客户端 · 交互已定稿 | 根据已确认的导入流程，只给界面方案。覆盖窄窗口、键盘焦点、错误定位和高对比度。 | 界面层次、组件状态与可访问性要求可以交给开发 |
| 后台服务 · 需求和契约都已定稿 | 按此接口契约实现重试幂等，只改订单服务。补单测并本地自测，给出提测说明，别部署。 | 改动与契约对应，有执行命令、结果和未测范围 |

产品与设计已有独立团队时，开发者选装 `engineering` 和 `quality` 即可。指定“按定稿直接开发”能复用已确认的材料。遇到两个版本的契约冲突，应指出受影响的行为和需要确认的决定。

## 12 个技能怎么叫

`dev-workflows list` 查看内置清单，`dev-workflows doctor` 核对实际安装。将上表的 `report-progress` 换成下表的技能标识即可显式调用。

| 可以这样说 | 技能标识 | 能力包 |
|---|---|---|
| 已有工单和部分原型，我该从哪里开始 | `select-workflow` | `core` |
| 接手这份代码，找出运行和测试入口 | `assess-project` | `core` |
| 只判断这份工单能否开工 | `check-development-readiness` | `core` |
| 报告本次迭代的进度和缺口 | `report-progress` | `core` |
| 先讨论供应商准入，今天只讨论 | `discuss-requirements` | `product` |
| 设计退回重提的交互，沿用现有视觉 | `design-interactions` | `design` |
| 流程不变，给我列表界面的视觉方案 | `design-user-interfaces` | `design` |
| 先给出任务依赖和实施顺序 | `plan-implementation` | `engineering` |
| 按已确认的工单和定稿直接开发，完成自测并给提测说明 | `implement-feature` | `engineering` |
| 只审查差异，不修改文件 | `review-code` | `engineering` |
| 为权限规则写用例，暂不执行 | `write-test-cases` | `quality` |
| 执行本地回归，报告真实结果与阻塞 | `run-tests` | `quality` |

自动选择取决于工具版本、客户端配置和模型。没有自动匹配时请显式选择。技能中的操作约束需要客户端权限配合，敏感项目建议使用受限的只读会话。讨论和设计草案不代表批准，编码和测试不含生产授权。

## 把要求说清楚

已知道要什么时，直接说交付物。只有拿不准起点时才请工具选择工作流。多个交付物可以明确说出先后顺序。

| 这样说 | 期望结果 |
|---|---|
| “这张单子该怎么测？列个清单就好，先别跑。” | 只设计测试用例。列操作和预期，统一标 `NOT_RUN` |
| “把现成的单测跑一下。” | 核对环境并运行获准的测试，保留证据和未测范围 |
| “只汇总这份测试报告的进度，100 字以内。” | 按已有记录汇总，不补跑测试 |
| “先设计交互，再根据它单独列验收用例。” | 按顺序交付两项，验收用例保持未执行 |

**控制篇幅**　默认采用 `standard`，给关键结果、必要依据及风险。“简单说”或“只给结论”对应 `brief`。“完整方案”或“详细用例表”对应 `detailed`。指定的格式、条数与字数优先。要求简短仍需保留关键失败和未验证范围，要求详细也不会增加执行权限。

**控制取材**　`list` 里的默认上下文表示这项任务从哪里开始。已给足信息时直接作答。纯讨论、概念设计和按材料制定计划时跳过例行目录及 Git 检查。

| 默认上下文 | 典型任务 | 取材边界 |
|---|---|---|
| `conversation` | 选择入口、讨论需求、设计 UE 或 UI | 先用对话。指定了原型或设计稿时按需读取 |
| `documents` | 判断开工、汇总进度、制定计划、编写用例 | 先用对话和指定资料。要求结合现有实现或核实仓库进度时定向读代码 |
| `repository` | 接手工程、审查变更 | 按需只读相关代码、差异和版本。只给了局部补丁时说明覆盖范围 |
| `execution` | 实际运行测试 | 在授权环境核对脚本、运行与清理 |
| `implementation` | 开发和自测 | 只修改约定范围并验证，不擅自发布 |

这些规则随每个技能安装，用户无需先加载通用技能。客户端可能仍自行选择工具。需要严格限制操作时，请同时使用客户端权限设置。

## 用工单 248 练习一次真实开发

安装包和源码都包含 `examples/request-248` 与 `tests/check-request.py`。示例已有产品验收条件、设计交接和接口契约。练习需 Python 3.10 或更高版本和 `engineering` 能力包，无需另下源码或连接外部业务服务。

**1. 复制工程。** 在解压目录或源码根目录执行以下命令。保留这个终端，稍后还会用到变量 `practice`。

```sh
practice=$(mktemp -d)
cp -R examples/request-248 "$practice/request-248"
(cd "$practice/request-248" && python3 -B -m unittest -v)
echo "$practice/request-248"
```

应有 2 项原有单测通过。Windows 可手动将 `examples\request-248` 复制到单独目录，在副本目录运行 `py -3 -B -m unittest -v`。

**2. 在客户端打开刚才的副本目录。** 让客户端只在副本里工作。

> 按 README 中已确认的工单 248 直接开发。在 approval.py 实现 Application.resubmit，补本地单测并运行，保留既有行为。只做服务逻辑，不改 UI，最后给我简短的提测说明。

**3. 检查结果。** 阅读差异和测试输出后，在原来的解压目录或源码根目录运行独立验收。脚本会加载副本中的 Python 代码，请先确认内容可信。

```sh
python3 -B tests/check-request.py "$practice/request-248"
```

Windows 在原目录运行 `py -3 -B tests\check-request.py "副本目录的完整路径"`。成功时可看到 8 项检查通过，覆盖权限、重放、状态和审批轮次。尚未实现方法时脚本返回 `NOT_RUN`。这些检查只覆盖示例的服务行为。

## 遇到问题时

- **文件复核成功，目标客户端没有技能**。检查结果中是否列出了该客户端。在解压目录明确运行 `./dev-workflows doctor --tool codex --pack all`，按实际客户端和能力包替换参数。默认 `doctor` 只优先查看已有登记。若出现自定义目录提示，核对 `CODEX_HOME` 或 `CLAUDE_CONFIG_DIR`。新用户可在向导用 `l custom` 选择已存在的个人目录，已有登记要沿用原环境。
- **新终端找不到管理器**。Zsh 或 Bash 加载 `source "$HOME/.dev-workflows/shell/activate.sh"`，Windows PowerShell 加载 `. "$HOME\.dev-workflows\shell\activate.ps1"`。有同名冲突时请保留原命令并使用完整路径。macOS 或 Linux 用 `"$HOME/.dev-workflows/manager/dev-workflows" doctor`，Windows PowerShell 用 `& "$HOME\.dev-workflows\manager\dev-workflows.exe" doctor`。仅使用已安装技能时可以继续在客户端操作。
- **Cursor 发现多份相同技能**。先用 `./dev-workflows optimize --dry-run` 查看可整理的同版本独立副本，整理会移除对应的独立副本并替换上次快照。需要保留上次回滚机会时先停在预览。用户手写技能请保留并单独检查。
- **菜单里没有对应技能**。确认装了目标能力包，在解压目录执行 `./dev-workflows doctor --tool codex --pack engineering` 等诊断命令。重开本地会话，Cursor 可先运行 `Developer: Reload Window`。共享目录、工作区同名技能和组织策略都会影响可见性。
- **自然语言选错技能**。在新会话显式选中目标技能，以同一条请求复测。检查实际加载记录，分开记录自动选择和显式调用的结果。
- **主会话能用，子代理没用**。不同的执行上下文可能有独立的技能目录和指令。需要委派时，请在子任务里写明目标技能、资料与操作范围，并核对它实际读取的内容。此版本不负责创建或调度子代理。

### 如果客户端在读技能之前就查询目录

首次使用可直接说出任务。若观察到工具把 `pwd`、`ls` 或 Git 查询和读取技能文件放进同一条命令，技能正文中的约束对这条命令生效太晚。可以把随包的 [session-guidance.md](session-guidance.md) 内容作为本次会话的协作约定，再提出原问题。核对工具调用记录，确认只读取了必要的材料。

这份约定对三种工具通用，不含项目路径或技能名。若已自动加载，避免再重复添加。即使使用约定，仍需以实际调用记录和文件差异为准。
