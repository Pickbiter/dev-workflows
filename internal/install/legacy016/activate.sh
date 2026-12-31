# Managed by dev-workflows. The startup file and setup source this same loader.
# No profile edits. Only an isolated directory is appended to this process.
if [ -z "${BASH_VERSION:-}${ZSH_VERSION:-}" ] || [ ! -x "$HOME/.local/bin/dev-workflows" ]; then
    [ "${1:-}" = --startup ] || printf '%s\n' '无法启用，请用 Bash 或 Zsh 并核对管理器路径。' >&2
    return 1
fi

if alias dev-workflows >/dev/null 2>&1 || command -v dev-workflows >/dev/null 2>&1; then
    # Avoid replacing a function edited by the user, even in the same shell.
    if [ "${1:-}" = --startup ]; then
        :
    elif ! alias dev-workflows >/dev/null 2>&1 && [ -n "${__dw016_function:-}" ] &&
         [ "$(typeset -f dev-workflows 2>/dev/null)" = "$__dw016_function" ]; then
        printf '%s\n' '当前终端已启用，无需重复加载 · dev-workflows doctor'
    elif ! alias dev-workflows >/dev/null 2>&1 && [ "${1:-}" = --after-setup ]; then
        case "$(command -v dev-workflows)" in
            "$HOME/.local/bin/dev-workflows")
                printf '%s\n' '当前终端可用 · dev-workflows doctor' ;;
            "$HOME/bin/dev-workflows"|"$HOME/tools/bin/dev-workflows"|"$HOME/scripts/bin/dev-workflows"|"$HOME/commands/dev-workflows"|"$HOME/.dev-workflows/bin/dev-workflows")
                printf '当前终端可用 · ~/%s 转发至已安装的管理器\n' "$(name=$(command -v dev-workflows); printf '%s' "${name#"$HOME/"}")"
                printf '%s\n' 'dev-workflows doctor' ;;
            *) printf '%s\n' '已保留现有 dev-workflows 入口。请用 type -a dev-workflows 核对来源。' '本次安装可用 "$HOME/.local/bin/dev-workflows" doctor' ;;
        esac
    elif ! alias dev-workflows >/dev/null 2>&1 &&
         [ "$(command -v dev-workflows)" = "$(type -P dev-workflows 2>/dev/null || whence -p dev-workflows 2>/dev/null)" ] &&
         "$HOME/.local/bin/dev-workflows" doctor --check-command >/dev/null 2>&1; then
        printf '%s\n' '当前终端可用 · dev-workflows doctor'
    else
        printf '%s\n' '已保留现有 dev-workflows 入口。请用 type -a dev-workflows 核对来源。' '本次安装可用 "$HOME/.local/bin/dev-workflows" doctor'
    fi
elif [ -n "${__dw016_function+x}${__dw016_path+x}" ]; then
    [ "${1:-}" = --startup ] || printf '%s\n' '已有同名会话变量，保留原状。请使用 "$HOME/.local/bin/dev-workflows" doctor'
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
        if [ -x "$HOME/.local/bin/dev-workflows" ] && [ -f "$HOME/.dev-workflows/shell/activate.sh" ]; then
            "$HOME/.local/bin/dev-workflows" "$@" || _dw_result=$?
        else
            _dw_result=127
            printf '%s\n' '管理器或启用脚本已移除，已清理当前终端的临时入口。' >&2
        fi
        if [ ! -x "$HOME/.local/bin/dev-workflows" ] || [ ! -f "$HOME/.dev-workflows/shell/activate.sh" ]; then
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
        if [ -n "${__dw016_path:-}" ]; then
            printf '%s\n' '已在当前终端和继承 PATH 的子进程中启用 · dev-workflows doctor --check-command'
        else
            printf '%s\n' '仅当前终端函数可用，未追加 PATH。脚本请使用 "$HOME/.local/bin/dev-workflows"'
        fi
        printf '%s\n' '独立新窗口如找不到命令，可加载' 'source "$HOME/.dev-workflows/shell/activate.sh"'
    fi
fi
