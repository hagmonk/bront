#!/bin/sh
# Exercise real Rex mouse encoding on a private Unix socket, without a GUI.
set -eu
unset REX_BLOCK REX_CLIENT REX_SERVER REX_CONFIG
tmp=$(mktemp -d /tmp/bront-mouse.XXXXXXXX)
sock="unix://$tmp/rex.sock"
rx() { rex --autostart=false -S "$sock" "$@"; }
cleanup() {
  rx server stop --state-dir "$tmp/state" >/dev/null || true
  rm -r "$tmp"
}
trap cleanup EXIT
trap 'exit 1' HUP INT TERM
go build -o "$tmp/bront" ./cmd/bront
: > "$tmp/init.lua"
rx server start --config "$tmp/init.lua" --state-dir "$tmp/state" >/dev/null

# Both targets match by session name, even before producing any output.
fixture=$(rx new Needles --json --shell=none -- /bin/cat)
sid=$(printf '%s' "$fixture" | jq -er .session_id)
bid=$(printf '%s' "$fixture" | jq -er '.initial_windows[0].block_ids[0]')
rx run -s "$sid" -b "$bid" --split=below --shell=none -- /bin/cat >/dev/null

# Rex has no screen-changed event. Relay the picker PTY with a bell after
# each write so the test can wait on block events, even for partial frames.
cat > "$tmp/relay.py" <<'PY'
import os, pty, sys
def read(fd):
    buf = os.read(fd, 65536)
    return buf + b"\a" if buf else buf
pty.spawn(sys.argv[1:], master_read=read)
PY
picker=$(rx new Picker --json --env REX_SERVER="$sock" --env PATH="$PATH" --shell=none -- \
  "$(command -v uv)" run --no-project --offline python "$tmp/relay.py" \
  /bin/sh -c 'stty rows 24 cols 80; exec "$@"' sh "$tmp/bront" grep --pick --session "$sid" Needles)
session=$(printf '%s' "$picker" | jq -er .session_id)
block=$(printf '%s' "$picker" | jq -er '.initial_windows[0].block_ids[0]')

rx do -s "$session" -b "$block" --for 10s --fail-fast -e '
  local a, step = rex.args, 1
  local function terminal(method, args)
    args.session_id, args.block_id = a.session, a.block
    return assert(rex.block.call("com.superlogical.terminal", method, args))
  end
  local function send(kind, payload)
    assert(rex.call("block.event", {session_id=a.session,block_id=a.block,
      event={type=kind,payload=payload}}))
  end
  local function check()
    local screen = terminal("format",{format="text",trim=true}).content
    local expected = ({"Pane 1/2","Pane 2/2","Pane 1/2","Newest first","Oldest first",
      "Needles core","Needles x","Needles word","Needles y","Needles z","F2 Input"})[step]
    if not screen:find(expected,1,true) then return end
    step = step + 1
    if step == 2 then
      local modes = terminal("modes",{})
      local on = {}
      for _,m in ipairs(modes.modes) do on[m.number] = m.set end
      assert(modes.screen == "alternate" and on[1002] and on[1006], "missing SGR mouse reporting")
      send("mouse",{x=4,y=6,action="press",button="left"})
      send("mouse",{x=4,y=6,action="release",button="left"})
    elseif step == 3 then
      send("wheel",{x=4,y=6,delta_y=-1})
    elseif step == 4 then
      -- Kitty keyboard encoding of Ctrl+D, followed by the equivalent header click.
      terminal("input",{parts={{text="\27[100;5u"}}})
    elseif step == 5 then
      send("mouse",{x=16,y=2,action="press",button="left"})
      send("mouse",{x=16,y=2,action="release",button="left"})
    elseif step == 6 then
      terminal("input",{parts={{text=" core"}}})
    elseif step == 7 then
      -- Kitty Alt+Backspace then a sentinel to reveal the cursor position.
      terminal("input",{parts={{text="\27[127;3ux"}}})
    elseif step == 8 then
      terminal("input",{parts={{text="\127word"}}})
    elseif step == 9 then
      -- Traditional Option-Delete sends ESC DEL.
      terminal("input",{parts={{text="\27\127y"}}})
    elseif step == 10 then
      assert(rex.call("client.key",{session_id=a.session,block_id=a.block,
        key={key="backspace",action="press",mods="alt",consumed_mods="",text="",unshifted_codepoint=0,composing=false}}))
      terminal("input",{parts={{text="z"}}})
    elseif step == 11 then
      terminal("input",{parts={{text="\27OQ"}}})
    else
      print("mouse test passed")
      rex.stop()
    end
  end
  rex.on("block_event",function(_,ev)
    if ev.block_id == a.block and ev.name == "bell" then check() end
  end)
  assert(rex.call("session.attach",{session_id=a.session}))
  check()
' session="$session" block="$block" > "$tmp/result"
grep -x "mouse test passed" "$tmp/result"
