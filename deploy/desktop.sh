#!/usr/bin/env bash
set -euo pipefail

release=https://github.com/azrila-com/zehin-ai/releases/latest/download
app="Zehin AI.app"
settings="$HOME/Library/Application Support/com.azrila.zehin"

fail() {
  echo "Zehin AI cannot install: $*" >&2
  exit 1
}

check_system() {
  [ "$(uname -s)" = Darwin ] || fail "this command installs the desktop app on a Mac. The server uses install.sh."
}

download() {
  folder=$(mktemp -d)
  trap 'rm -rf "$folder"' EXIT

  echo "Downloading Zehin AI."
  curl -fsSL "$release/Zehin-AI.app.tar.gz" | tar -xz -C "$folder" 2>/dev/null ||
    fail "the download did not complete. Check the connection, then run the command again."

  codesign --verify --deep --strict "$folder/$app" 2>/dev/null ||
    fail "the downloaded app is damaged. Run the command again."
}

replace() {
  target=/Applications
  [ -w "$target" ] || target=$HOME/Applications
  mkdir -p "$target"

  if pkill -x zehin-desktop; then
    while pgrep -x zehin-desktop >/dev/null; do sleep 0.2; done
  fi

  rm -rf "$target/$app"
  mv "$folder/$app" "$target/"
}

remember() {
  local address=${1:-}
  [ -n "$address" ] || return 0

  case "$address" in
    *://*) ;;
    *) address=https://$address ;;
  esac

  mkdir -p "$settings"
  printf '%s' "$address" >"$settings/server-address"
}

main() {
  check_system
  download
  replace
  remember "$@"

  open "$target/$app"
  echo "Zehin AI is installed in $target."
}

main "$@"
