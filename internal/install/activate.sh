# Managed by dev-workflows. Source this file from Bash or Zsh.
if [ -z "${BASH_VERSION:-}${ZSH_VERSION:-}" ] || [ ! -x "$HOME/.local/bin/dev-workflows" ]; then
    printf '%s\n' '无法启用，请用 Bash 或 Zsh 并核对管理器路径。' >&2
    return 1
elif alias dev-workflows >/dev/null 2>&1 || command -v dev-workflows >/dev/null 2>&1; then
    if [ "${1:-}" = "--after-setup" ] && ! alias dev-workflows >/dev/null 2>&1 && [ "$(command -v dev-workflows)" = "$HOME/bin/dev-workflows" ]; then
        printf '%s\n' '当前终端可用 · ~/bin/dev-workflows 转发至已安装的管理器' 'dev-workflows doctor'
    elif [ "$(command -v dev-workflows)" = "$HOME/.local/bin/dev-workflows" ]; then
        printf '%s\n' '当前终端可用 · dev-workflows doctor'
    else
        printf '%s\n' '已保留现有 dev-workflows 入口。请用 type -a dev-workflows 核对来源。' '本次安装可用 "$HOME/.local/bin/dev-workflows" doctor'
    fi
else
    function dev-workflows {
        if [ ! -x "$HOME/.local/bin/dev-workflows" ] || [ ! -f "$HOME/.dev-workflows/shell/activate.sh" ]; then
            unset -f dev-workflows
            printf '%s\n' '管理器或启用脚本已移除，已清理当前终端的临时入口。' >&2
            return 127
        fi
        if "$HOME/.local/bin/dev-workflows" "$@"; then
            if [ ! -e "$HOME/.local/bin/dev-workflows" ] || [ ! -e "$HOME/.dev-workflows/shell/activate.sh" ]; then
                unset -f dev-workflows
            fi
        else
            return "$?"
        fi
    }
    printf '%s\n' '已在当前终端启用 · dev-workflows doctor' '如新终端没有此命令，可再次加载' 'source "$HOME/.dev-workflows/shell/activate.sh"'
fi
