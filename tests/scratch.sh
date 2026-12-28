#!/bin/sh
# Integration test for the real Rex CLI on a private, disposable Unix socket.
set -eu
unset REX_BLOCK REX_CLIENT REX_SERVER REX_CONFIG
BRONT_REX=$(command -v rex)
export BRONT_REX
tmp=$(mktemp -d /tmp/bront-test.XXXXXXXX)
BRONT_SOCKET=unix://$tmp/test.sock
export BRONT_SOCKET
cleanup() {
  "$BRONT_REX" --autostart=false -S "$BRONT_SOCKET" server stop --state-dir "$tmp/state" >/dev/null || true
  rm -rf "$tmp"
}
trap cleanup EXIT
go build -o "$tmp/bront" ./cmd/bront
"$tmp/bront" lua > "$tmp/bront.lua"
# The picker itself runs inside the scratch server. Pin its child CLI to
# this same socket even when Rex supplies a minimal launch environment.
cat > "$tmp/picker" <<EOF
#!/bin/sh
export REX_SERVER="$BRONT_SOCKET"
export PATH="$(dirname "$BRONT_REX"):\$PATH"
exec "$tmp/bront" "\$@"
EOF
chmod +x "$tmp/picker"
cat > "$tmp/init.lua" <<EOF
-- Stub only the interactive choice. Use the real Rex launch and focus APIs.
rex.ui.pick = function() return "custom_1" end
dofile("$tmp/bront.lua").setup{
 binary = "$tmp/picker",
 grep = {key = "ctrl+b>/"},
 navigation = {back_key = "alt+cmd+[", forward_key = "alt+cmd+]"},
 launch = {split_key = "cmd+enter", tab_key = "cmd+t",
           programs = {{title = "Fixture", command = {"/bin/cat"}}}},
 reorder = {input_keys = {"enter"}, reorder_key = "ctrl+shift+o"},
 recover = true,
}
EOF
"$BRONT_REX" --autostart=false config check "$tmp/init.lua" --json | jq -e '(.diagnostics | length) == 0 and (.actions | length) == 9 and (.bindings | length) == 7' >/dev/null
cat > "$tmp/rex" <<'EOF'
#!/bin/sh
exec "$BRONT_REX" -S "$BRONT_SOCKET" "$@"
EOF
chmod +x "$tmp/rex"
export PATH="$tmp:$PATH"
cat > "$tmp/fake.go" <<'EOF'
package main
import ("os"; "io")
func main(){io.Copy(io.Discard,os.Stdin)}
EOF
go build -o "$tmp/pi" "$tmp/fake.go"
id=12345678-1234-1234-1234-123456789abc
rex server start --config "$tmp/init.lua" --state-dir "$tmp/state" >/dev/null
created=$(rex --autostart=false new Bront --json --shell=none -- "$tmp/pi" --session "$id")
sid=$(printf '%s' "$created" | jq -er .session_id)
bid=$(printf '%s' "$created" | jq -er '.initial_windows[0].block_ids[0]')
# Advertise the desktop actions on a private CLI connection. Inspect the
# returned queue without touching a real app or routing to another host.
rex --autostart=false do -s "$sid" -b "$bid" --fail-fast --for 15s - session="$sid" block="$bid" <<'LUA'
local s,b=rex.args.session,rex.args.block
assert(rex.call("session.attach",{session_id=s}))
assert(rex.call("client.keymap",{actions={
  {name="client.navigate.back",kind="client",title="Navigate Back"},
  {name="client.navigate.forward",kind="client",title="Navigate Forward"},
}}))
local function press(action,remote,expected)
  local args={action=action,session_id=s,block_id=b,servers={{name="elsewhere",id="test"}}}
  if remote then args.server="elsewhere" end
  local r=assert(rex.call("client.action",args))
  assert(#r.client_actions==1 and r.client_actions[1].action==expected, rex.json.encode(r))
end
press("bront_back",true,"client.navigate.back")
press("bront_forward",false,"client.navigate.forward")
press("bront_forward",true,"client.navigate.forward")
press("bront_back",false,"client.navigate.back")
print("remote navigation passed")
LUA
rex --autostart=false run -s "$sid" -b "$bid" --split=below --shell=none --focus=false --wait --keep-open -- /bin/sh -c \
  'awk "BEGIN {for(i=1;i<=20000;i++) print i, \"scrollback payload for Bront test\"; print \"end marker\"}"' >/dev/null
bront grep --session "$sid" --words --json 'Bront "end marker" "1 scrollback"' > "$tmp/results"
jq -e 'length == 1 and .[0].count > 2' "$tmp/results" >/dev/null
BRONT_SCRATCH_RESULTS="$tmp/results" go test -count=1 -run '^TestFocusScratchResult$' ./internal/grep
rex --autostart=false session inspect "$sid" --json | jq -e --arg dest "$(jq -er '.[0].block_id' "$tmp/results")" \
  '.windows[0].focused_block_id == $dest' >/dev/null
bront identify --session "$sid" --block "$bid" | jq -e --arg id "$id" '.agent == "pi" and .id == $id' >/dev/null
# Reproduce a click through the layer by moving Rex focus to the tiled
# terminal. Wait for the picker's own exit and verify both splits remain.
args=$(jq -nc --arg s "$sid" --arg b "$bid" '{session_id:$s,block_id:$b,action:"bront_grep"}')
picker=$(rex --autostart=false api call client.action "$args" | jq -er '.result.block_ids[0]')
rex --autostart=false do -s "$sid" -b "$bid" --for 10s --fail-fast -e '
  local a=rex.args
  rex.on("block_closed", function(_,ev)
    if ev.block_id==a.picker then print(ev.reason); rex.stop() end
  end)
  local view=assert(rex.call("session.attach",{session_id=a.session})).view
  assert(view.windows[1].focused_block_id==a.picker)
  assert(rex.call("session.focus_block",{session_id=a.session,block_id=a.block}))
' session="$sid" block="$bid" picker="$picker" > "$tmp/dismiss"
grep -qx exit "$tmp/dismiss"
rex --autostart=false session inspect "$sid" --json | jq -e --arg dest "$bid" \
  '.windows[0] | .focused_block_id == $dest and (.layers|length)==1 and (.layers[0].blocks|length)==2' >/dev/null
bront recover snapshot --state-dir "$tmp/backup"
rex --autostart=false server stop --state-dir "$tmp/state" >/dev/null
rex server start --config "$tmp/init.lua" --state-dir "$tmp/state" >/dev/null
bront recover restore --state-dir "$tmp/backup" > "$tmp/plan"
grep -F "$bid" "$tmp/plan" | grep -F 'would resume'
test ! -e "$tmp/backup/restore.json"
# Exercise the real launcher without invoking an agent or a desktop client.
fixture=$(rex --autostart=false new Before --json --shell=none -- /bin/cat)
sid=$(printf '%s' "$fixture" | jq -er .session_id)
bid=$(printf '%s' "$fixture" | jq -er '.initial_windows[0].block_ids[0]')
for action in bront_split bront_tab; do
  args=$(jq -nc --arg s "$sid" --arg b "$bid" --arg action "$action" '{session_id:$s,block_id:$b,action:$action}')
  rex --autostart=false api call client.action "$args" > "$tmp/response"
  target=$(jq -er '.result.block_ids[0]' "$tmp/response")
  window=$(jq -er --arg sid "$sid" '.client_actions[] | select(.action=="session.select" and .args.session_id==$sid) | .args.window_id' "$tmp/response")
  rex --autostart=false session inspect "$sid" --json | jq -e --arg target "$target" --arg window "$window" \
    '.active_window_id==$window and any(.windows[]; .window_id==$window and .focused_block_id==$target)' >/dev/null
done
# Model a Mac client that applies session.select only after client.action
# returns. Reposition the new tab before processing the queued selection.
rex --autostart=false do -s "$sid" -b "$target" --for 8s --fail-fast - session="$sid" block="$target" <<'LUA' > "$tmp/selection"
local s,b=rex.args.session,rex.args.block
local before=assert(rex.call("session.attach",{session_id=s})).view
assert(rex.call("client.keymap",{actions={
  {name="session.select",kind="client",title="Go to Session"},
}}))
local r=assert(rex.call("client.action",{action="bront_tab",session_id=s,block_id=b,origin="key"}))
local w,p=r.result.window_id,r.result.block_ids[1]
local selection=r.client_actions[1]
assert(#r.client_actions==1 and selection.action=="session.select")
assert(selection.args.session_id==s and selection.args.window_id==w)
local function active() return assert(rex.call("session.view",{session_id=s})).active_window_id end
assert(active()==before.active_window_id and active()~=w)
assert(rex.call("session.move_window",{session_id=s,window_id=w,before_window_id=before.windows[1].window_id}))
assert(rex.call("session.focus_window",selection.args))
assert(active()==w)
local terminal="com.superlogical.terminal"
local function check()
  local screen=assert(rex.block.call(terminal,"format",{session_id=s,block_id=p})).content
  if screen:find("zdone",1,true) then print("selected"); rex.stop() end
end
rex.on("block_event",function(_,ev)
  if ev.block_id==p and ev.name=="bell" then check() end
end)
-- Only the sentinel is addressed. The first key follows actual session focus.
assert(rex.call("client.key",{session_id=s,key={key="key_z",action="press",mods="",
  consumed_mods="",text="z",unshifted_codepoint=122,composing=false}}))
assert(rex.block.call(terminal,"input",{session_id=s,block_id=p,parts={{text="done\7\r"}}}))
check()
LUA
grep -qx selected "$tmp/selection"
# Run a real shell pipeline in both destinations. Pin a clean shell for
# the fixture so no interactive user history or startup scripts are touched.
cat >> "$tmp/init.lua" <<'LUA'
rex.ui.pick = function() return "run" end
rex.ui.input = function()
  return [[printf '%s\n' 'alpha beta' | /usr/bin/tr a-z A-Z && printf 'path=%s\a' "$PWD"]]
end
local block = rex.layout.block
rex.layout.block = function(args)
  assert(args.options.initial_input and not args.options.command)
  args.options.shell = "/bin/sh"
  return block(args)
end
LUA
rex --autostart=false config reload >/dev/null
mkdir "$tmp/run here"
dir=$(cd "$tmp/run here" && pwd -P)
fixture=$(rex --autostart=false new Command --json --cwd "$dir" --shell=none -- /bin/cat)
sid=$(echo "$fixture"|jq -er .session_id)
bid=$(echo "$fixture"|jq -er '.initial_windows[0].block_ids[0]')
for action in bront_split bront_tab; do
  args=$(jq -nc --arg s "$sid" --arg b "$bid" --arg action "$action" '{session_id:$s,block_id:$b,action:$action}')
  target=$(rex --autostart=false api call client.action "$args" |jq -er '.result.block_ids[0]')
  rex --autostart=false do -s "$sid" -b "$target" --for 8s --fail-fast -e '
    local a=rex.args
    local function check()
      local text=rex.block.call("com.superlogical.terminal","format",{
        session_id=a.session,block_id=a.block,trim=true,unwrap=true
      }).content
      if text:find("ALPHA BETA",1,true) and text:find("path="..a.cwd,1,true) then
        print("ran")
        rex.stop()
      end
    end
    rex.on("block_event",function(_,ev)
      if ev.block_id==a.block and ev.name=="bell" then check() end
    end)
    assert(rex.call("session.attach",{session_id=a.session}))
    check()
  ' session="$sid" block="$target" cwd="$dir" |grep -qx ran
  rex --autostart=false session inspect "$sid" --json | jq -e --arg b "$target" \
    '.active_window_id as $w | any(.windows[]; .window_id==$w and .focused_block_id==$b)' >/dev/null
done
printf "scratch test passed\\n"
