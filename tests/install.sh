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
rex.ui.input = function(args)
  assert(args.value:find("pi --session 12345678-1234-1234-1234-123456789abc", 1, true))
  return "must not execute or return this"
end
rex.ui.pick = function(args)
  if args.items[1].id == "reveal" then
    assert(args.title:find("pi · PID", 1, true))
    return "reveal"
  end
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
for action in bront_split bront_tab bront_inspect; do
  args=$(jq -nc --arg s "$sid" --arg b "$bid" --arg a "$action" '{session_id:$s,block_id:$b,action:$a}')
  rx api call client.action "$args" >/dev/null
done
# Keep a placed block, a detached block and a session that acquires a block
# while the picker is open. Only the genuinely empty session should close.
empty=$(rx api call session.create '{"label":"Empty"}' | jq -er .session_id)
busy=$(rx api call session.create '{"label":"Busy"}' | jq -er .session_id)
hidden=$(rx api call session.create '{"label":"Detached"}' | jq -er .session_id)
rx do -s "$hidden" -e '
  local id=rex.args.id
  assert(rex.call("session.attach",{session_id=id}))
  assert(rex.call("session.new_block",{session_id=id,flavor="com.superlogical.terminal.shell",
    options={command={"/bin/cat"}}}))
' id="$hidden"
cp "$tmp/installed" "$REX_CONFIG"
cat >> "$REX_CONFIG" <<LUA
rex.ui.pick = function(opts)
  if not opts.multiple then
    assert(#opts.items==1 and opts.items[1].id=="$busy")
    return nil,"cancelled"
  end
  assert(#opts.items==2 and opts.items[1].id=="$empty" and opts.items[2].id=="$busy")
  assert(rex.call("session.new_block",{session_id="$busy",flavor="com.superlogical.terminal.shell",
    options={command={"/bin/cat"}}}))
  return {"$busy","$empty"}
end
LUA
rx config reload >/dev/null
rx api call client.action '{"action":"bront_close_empty","args":{"preview":true}}' |
  jq -e '.result.count==2 and .result.skipped==0' >/dev/null
rx api call client.action '{"action":"bront_close_empty"}' |
  jq -e '.result.closed==1 and .result.skipped==1' >/dev/null
rx ls --json | jq -e --arg a "$sid" --arg b "$busy" --arg c "$hidden" \
  '([.sessions[].session_id]|sort)==([$a,$b,$c]|sort)' >/dev/null
rx session kill "$sid" "$busy" "$hidden" >/dev/null
cp "$tmp/installed" "$REX_CONFIG"
"$b" settings | jq -e '.search and .launch and .navigation and .cleanup and (.yolo or .audit or .reorder | not)' >/dev/null
"$b" settings search=false launch=false navigation=false cleanup=false inspect=false | jq -e '.search==false' >/dev/null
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
