#!/bin/sh
# Finder may launch from any directory. A child console is opt-in.
cd -P "$(dirname "$0")" || exit 1
./dev-workflows setup --shell-setup
status=$?
if [ "$status" -eq 10 ]; then
    status=0
    if [ -t 0 ]; then
        printf '\n输入 y 在此窗口打开临时 Bash 并启用 dev-workflows，回车关闭。'
        IFS= read -r answer
        case "$answer" in
            y|Y) exec /bin/bash --noprofile --rcfile "$HOME/.dev-workflows/shell/activate.sh" -i ;;
        esac
        exit 0
    fi
fi
if [ -t 0 ]; then
    printf '\n按回车关闭窗口。'
    IFS= read -r answer
fi
exit "$status"
