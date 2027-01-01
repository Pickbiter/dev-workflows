# Managed by dev-workflows. The startup file and setup source this same loader.
# No profile edits. Only an isolated directory is appended to this process.
if [ -z "${BASH_VERSION:-}${ZSH_VERSION:-}" ] || [ ! -x "$HOME/.dev-workflows/manager/dev-workflows" ]; then
    [ "${1:-}" = --startup ] || printf '%s\n' '无法启用，请用 Bash 或 Zsh 并核对管理器路径。' >&2
    return 1
fi

# A previous managed launcher can have disappeared while this shell was
# alive. Only invalidate a dead cached canonical name, never all Bash hashes,
# a live executable, a user alias or function, or an unrelated custom path.
if [ -n "${BASH_VERSION:-}" ] && ! alias dev-workflows >/dev/null 2>&1 &&
   ! typeset -f dev-workflows >/dev/null 2>&1 && (
    cached=$(builtin hash -t dev-workflows 2>/dev/null) || exit 1
    case "$cached" in
        "$HOME/.dev-workflows/manager/dev-workflows"|"$HOME/.local/bin/dev-workflows"|"$HOME/bin/dev-workflows"|"$HOME/tools/bin/dev-workflows"|"$HOME/scripts/bin/dev-workflows"|"$HOME/commands/dev-workflows"|"$HOME/.dev-workflows/bin/dev-workflows")
            [ ! -e "$cached" ] && [ ! -L "$cached" ] ;;
        *) exit 1 ;;
    esac
); then
    builtin hash -d dev-workflows 2>/dev/null || :
fi

if alias dev-workflows >/dev/null 2>&1 || command -v dev-workflows >/dev/null 2>&1; then
    # Startup stays silent and never runs a probe. For interactive activation
    # the installed manager checks ownership, actual PATH and child version.
    if [ "${1:-}" = --startup ]; then
        :
    elif ! alias dev-workflows >/dev/null 2>&1 && [ -n "${__dw016_function:-}" ] &&
         [ "$(typeset -f dev-workflows 2>/dev/null)" = "$__dw016_function" ]; then
        if "$HOME/.dev-workflows/manager/dev-workflows" doctor --check-command >/dev/null 2>&1; then
            printf '%s\n' '当前终端已启用，无需重复加载 · 独立子进程验证通过'
        else
            printf '%s\n' '保留当前终端函数，子进程未通过检查。请运行 "$HOME/.dev-workflows/manager/dev-workflows" doctor --check-command'
        fi
    elif ! alias dev-workflows >/dev/null 2>&1 && ! typeset -f dev-workflows >/dev/null 2>&1 &&
         [ -x "$(command -v dev-workflows)" ] &&
         "$HOME/.dev-workflows/manager/dev-workflows" doctor --check-command --shell-path "$(command -v dev-workflows)" >/dev/null 2>&1; then
        case "$(command -v dev-workflows)" in
            "$HOME/.dev-workflows/manager/dev-workflows")
                printf '%s\n' '当前终端可用 · 独立子进程验证通过 · dev-workflows doctor' ;;
            *)
                printf '当前终端可用 · ~/%s 转发至已安装的管理器 · 独立子进程验证通过\n' "$(name=$(command -v dev-workflows); printf '%s' "${name#"$HOME/"}")" ;;
        esac
    else
        printf '%s\n' '已保留现有 dev-workflows 入口。请用 type -a dev-workflows 核对来源。' '本次安装可用 "$HOME/.dev-workflows/manager/dev-workflows" doctor'
    fi
elif [ -n "${__dw016_function+x}${__dw016_path+x}" ]; then
    [ "${1:-}" = --startup ] || printf '%s\n' '已有同名会话变量，保留原状。请使用 "$HOME/.dev-workflows/manager/dev-workflows" doctor'
else
    # Never append a malformed element, add an empty search component, or
    # expose unrelated executables from a pre-existing general-purpose bin.
    case "$HOME" in
        *:*) : ;;
        *) case ":${PATH:-}:" in
            *":$HOME/.dev-workflows/bin:"*|::) : ;;
            *) if [ -x "$HOME/.dev-workflows/bin/dev-workflows" ] &&
                  [ ! -L "$HOME/.dev-workflows" ] && [ ! -L "$HOME/.dev-workflows/bin" ] &&
                  [ ! -L "$HOME/.dev-workflows/bin/dev-workflows" ] && (
                    set +f
                    if [ -n "${ZSH_VERSION:-}" ]; then setopt localoptions nullglob dotglob
                    else shopt -s nullglob dotglob; unset GLOBIGNORE; shopt -s dotglob; fi
                    set -- "$HOME"/.dev-workflows/bin/*
                    [ "$#" = 1 ] && [ "$1" = "$HOME/.dev-workflows/bin/dev-workflows" ]
                  ); then
                    __dw016_path="$PATH:$HOME/.dev-workflows/bin"
                    export PATH="$__dw016_path"
               fi ;;
        esac ;;
    esac
    # Child processes use the real file. This guard handles the shell's
    # cached command and the PATH segment we own when the manager disappears.
    function dev-workflows {
        local _dw_result=0
        if [ -x "$HOME/.dev-workflows/manager/dev-workflows" ] && [ -f "$HOME/.dev-workflows/shell/activate.sh" ]; then
            "$HOME/.dev-workflows/manager/dev-workflows" "$@" || _dw_result=$?
        else
            _dw_result=127
            printf '%s\n' '管理器或启用脚本已移除，已清理当前终端的临时入口。' >&2
        fi
        if [ ! -x "$HOME/.dev-workflows/manager/dev-workflows" ] || [ ! -f "$HOME/.dev-workflows/shell/activate.sh" ]; then
            if [ -n "${__dw016_path:-}" ] && [ "${PATH:-}" = "$__dw016_path" ]; then
                export PATH="${PATH%:"$HOME/.dev-workflows/bin"}"
            fi
            unset __dw016_function __dw016_path
            unset -f dev-workflows
        fi
        return "$_dw_result"
    }
    __dw016_function=$(typeset -f dev-workflows)
    if [ "${1:-}" != --startup ]; then
        if "$HOME/.dev-workflows/manager/dev-workflows" doctor --check-command >/dev/null 2>&1; then
            printf '%s\n' '已在当前终端和继承 PATH 的子进程中启用 · 独立子进程验证通过'
        else
            printf '%s\n' '仅设置了当前终端函数，子进程未通过检查。请运行 "$HOME/.dev-workflows/manager/dev-workflows" doctor --check-command'
        fi
        printf '%s\n' '新终端和独立 IDE 待验证。如找不到命令，可在目标终端加载' 'source "$HOME/.dev-workflows/shell/activate.sh"'
    fi
fi
