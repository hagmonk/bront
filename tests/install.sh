#!/bin/sh
# Exercise the actual bundle, settings transaction and reload on a private server.
set -eu
unset REX_CLIENT REX_BLOCK
tmp=$(mktemp -d /tmp/bront-install.XXXXXXXX)
export REX_CONFIG="$tmp/config with spaces/init.lua" REX_SERVER="unix://$tmp/test.sock"
rx() { rex --autostart=false -S "$REX_SERVER" "$@"; }
cleanup() {
  rx server stop --state-dir "$tmp/state" >/dev/null || return
  rm -rf "$tmp"
}
trap cleanup EXIT
go build -o "$tmp/bront" ./cmd/bront
b="$tmp/bront"
mkdir -p "$(dirname "$REX_CONFIG")"
echo 'rex.action{name="another_plugin",title="Existing",run=function() end}' > "$REX_CONFIG"
cp "$REX_CONFIG" "$tmp/original"
rx server start --config "$REX_CONFIG" --state-dir "$tmp/state" >/dev/null
"$b" install
"$b" settings | jq -e '.search and .launch and .navigation and (.yolo or .audit or .reorder | not)' >/dev/null
"$b" settings search=false launch=false navigation=false | jq -e '.search==false' >/dev/null
rx keymap --json | jq -e '[.actions[].name|select(startswith("bront_"))]==["bront_preferences"]' >/dev/null
"$b" settings search=true order=newest 'search_key=ctrl+b>/' >"$tmp/options"
"$b" install
"$b" settings | cmp - "$tmp/options"
cp "$REX_CONFIG" "$tmp/current"
if "$b" settings search_key=invalidkey >"$tmp/rejected" 2>&1; then exit 1; fi
cmp "$tmp/current" "$REX_CONFIG"
if REX_SERVER="unix://$tmp/missing.sock" "$b" settings search=false >"$tmp/disconnect" 2>&1; then exit 1; fi
cmp "$tmp/current" "$REX_CONFIG"
"$b" uninstall
cmp "$tmp/original" "$REX_CONFIG"
rx keymap --json | jq -e 'any(.actions[]; .name=="another_plugin") and all(.actions[]; (.name|startswith("bront_")|not))' >/dev/null
echo "install test passed"
