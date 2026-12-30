#!/bin/sh
# Finder may launch this script from any working directory.
cd -P "$(dirname "$0")" || exit 1
./dev-workflows setup
status=$?
if [ -t 0 ]; then
    printf '\n按回车关闭窗口。'
    IFS= read -r answer
fi
exit "$status"
