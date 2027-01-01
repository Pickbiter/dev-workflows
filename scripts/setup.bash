# Source from Bash. No CDPATH changes, exported functions or shell options.
if [ -z "${BASH_VERSION:-}" ]; then
    printf '%s\n' 'Use source ./setup.bash in Bash or source ./setup.zsh in Zsh.' >&2
    return 2 2>/dev/null || exit 2
fi
if [[ ${BASH_SOURCE[0]} == "$0" ]]; then
    printf '%s\n' '请在当前终端运行 source ./setup.bash' >&2
    exit 2
fi
if (
    if builtin alias dev-workflows >/dev/null 2>&1 ||
        { builtin typeset -f dev-workflows >/dev/null 2>&1 &&
          [ "$(builtin typeset -f dev-workflows)" != "${__dw016_function:-}" ]; }; then
        set -- --shell-conflict "$@"
    fi
    case "${BASH_SOURCE[0]}" in
        */*) exec "${BASH_SOURCE[0]%/*}/dev-workflows" setup --shell-setup "$@" ;;
        *) exec ./dev-workflows setup --shell-setup "$@" ;;
    esac
); then
    :
else
    case "$?" in
        10) builtin source "$HOME/.dev-workflows/shell/activate.sh" --after-setup ;;
        *) return "$?" ;;
    esac
fi
