#!/bin/sh
# Print a launch agent for the current user's local Rex server. No service
# changes here. Use a stable path for bront so upgrades can use kickstart.
set -eu
umask 077
bront=$(command -v bront)
rex=$(command -v rex)
for path in "$bront" "$rex"; do
    case "$path" in
        /*) test -x "$path" ;;
        *) echo "Expected an absolute executable path for $path" >&2; exit 1 ;;
    esac
done
for option in "$@"; do
    case "$option" in
        --apply|--claude-profiles|--preserve-agy-permissions) ;;
        *) echo "Unknown daemon option: $option" >&2; exit 2 ;;
    esac
done
file=$(mktemp)
trap 'rm -f "$file"' EXIT
trap 'exit 1' INT TERM HUP
plutil -create xml1 "$file"
plutil -insert Label -string com.github.hagmonk.bront.recovery "$file"
plutil -insert ProgramArguments -array "$file"
i=0
for arg in "$bront" --rex-cli "$rex" recover daemon "$@"; do
    plutil -insert "ProgramArguments.$i" -string "$arg" "$file"
    i=$((i + 1))
done
plutil -insert RunAtLoad -bool YES "$file"
plutil -insert KeepAlive -bool YES "$file"
plutil -insert ProcessType -string Background "$file"
plutil -insert StandardOutPath -string "$HOME/Library/Logs/bront-recovery.log" "$file"
plutil -insert StandardErrorPath -string "$HOME/Library/Logs/bront-recovery.log" "$file"
plutil -lint "$file" >/dev/null
cat "$file"
