# Source from zsh. Keep all setup work except activation in a child process.
if [ -z "${ZSH_VERSION:-}" ]; then
    printf '%s\n' 'Use source ./setup.bash in Bash or source ./setup.zsh in Zsh.' >&2
    return 2 2>/dev/null || exit 2
fi
if [[ $ZSH_EVAL_CONTEXT != *:file ]]; then
    printf '%s\n' '请在当前终端运行 source ./setup.zsh' >&2
    exit 2
fi
if (
    if builtin alias dev-workflows >/dev/null 2>&1 ||
        { builtin typeset -f dev-workflows >/dev/null 2>&1 &&
          [ "$(builtin typeset -f dev-workflows)" != "${__dw016_function:-}" ]; }; then
        set -- --shell-conflict "$@"
    fi
    exec "${${(%):-%N}:A:h}/dev-workflows" setup --shell-setup "$@"
); then
    :
else
    case "$?" in
        10) builtin source "$HOME/.dev-workflows/shell/activate.sh" --after-setup ;;
        *) return "$?" ;;
    esac
fi
