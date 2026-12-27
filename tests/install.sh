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
# The Mac app's server has no rex on PATH. A login-shell test alone would
# miss the failure in the real client.action -> rex.exec -> identify chain.
cli=$(command -v rex)
mkdir "$tmp/empty"
PATH="$tmp/empty" "$cli" --autostart=false -S "$REX_SERVER" server start --config "$REX_CONFIG" --state-dir "$tmp/state" >/dev/null
"$b" install
# A synthetic foreground Pi holds its session UUID in argv. Cancel the
# picker immediately after checking the offered choices. Never start an agent.
cat > "$tmp/pi.go" <<'GO'
package main
import ("io"; "os")
func main(){io.Copy(io.Discard,os.Stdin)}
GO
go build -o "$tmp/pi" "$tmp/pi.go"
cp "$REX_CONFIG" "$tmp/installed"
cat >> "$REX_CONFIG" <<'LUA'
rex.ui.pick = function(args)
  local r = rex.exec({"/usr/bin/which", "rex"})
  assert(not r.ok, "expected a restricted server PATH")
  assert(args.items[2].id == "fork" and args.items[2].title == "Fork this Pi conversation",
         args.items[1].subtitle or "missing fork")
  return nil, "cancelled"
end
LUA
rx config reload >/dev/null
source=$(rx new Source --json --shell=none -- "$tmp/pi" --session 12345678-1234-1234-1234-123456789abc)
sid=$(echo "$source"|jq -er .session_id)
bid=$(echo "$source"|jq -er '.initial_windows[0].block_ids[0]')
for action in bront_split bront_tab; do
  args=$(jq -nc --arg s "$sid" --arg b "$bid" --arg a "$action" '{session_id:$s,block_id:$b,action:$a}')
  rx api call client.action "$args" >/dev/null
done
rx session kill "$sid" >/dev/null
cp "$tmp/installed" "$REX_CONFIG"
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
