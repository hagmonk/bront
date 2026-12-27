#!/bin/sh
# Real client.key dispatch and durable pause/resume, without a desktop client.
set -eu
unset REX_BLOCK REX_CLIENT
tmp=$(mktemp -d /tmp/bront-sort.XXXXXXXX)
export REX_CONFIG="$tmp/init.lua" REX_SERVER="unix://$tmp/test.sock"
rx() { rex --autostart=false -S "$REX_SERVER" "$@"; }
start() { rx server start --config "$REX_CONFIG" --state-dir "$tmp/state" >/dev/null; }
stop() { rx server stop --state-dir "$tmp/state" >/dev/null; }
cleanup() { stop && rm -rf "$tmp"; }
trap cleanup EXIT
: > "$REX_CONFIG"
go build -o "$tmp/b" ./cmd/bront
start
"$tmp/b" install >/dev/null
"$tmp/b" settings reorder=true reorder_key=ctrl+shift+o >/dev/null
fixture() {
  # Expand the counter inside the disposable pane.
  # shellcheck disable=SC2016
  first=$(rx new Sort --json --shell=none -- /bin/sh -c '
    i=0
    while IFS= read -r line; do
      i=$((i+1))
      printf "seen %d %s\n\a" "$i" "$line"
    done')
  sid=$(echo "$first"|jq -er .session_id)
  a=$(echo "$first"|jq -er '.initial_windows[0].block_ids[0]')
  b=$(rx run -s "$sid" --json --shell=none -- /bin/cat|jq -er '.block_ids[0]')
  c=$(rx run -s "$sid" --json --shell=none -- /bin/cat|jq -er '.block_ids[0]')
}
order() {
  rx session inspect "$sid" --json | jq -e --arg a "$1" --arg b "$2" --arg c "$3" --arg focus "$c" '
    [.windows[].focused_block_id]==[$a,$b,$c] and
    (.active_window_id as $active|any(.windows[]; .window_id==$active and .focused_block_id==$focus))' >/dev/null
}
enter() {
  rx "do" -s "$sid" -b "$1" --json -e '
    local s=rex.args.session
    assert(rex.call("session.attach",{session_id=s}))
    return assert(rex.call("client.key",{session_id=s,block_id=rex.args.block,
      key={key="enter",action="press",mods="",consumed_mods="",text="",unshifted_codepoint=13,composing=false}}))
  ' session="$sid" block="$1" |jq -e '.handled==false' >/dev/null
}
toggle() {
  args=$(jq -nc --arg s "$sid" --arg b "$c" '{session_id:$s,block_id:$b,action:"bront_reorder"}')
  rx api call client.action "$args" | jq -e --argjson paused "$1" '.result.paused==$paused' >/dev/null
  "$tmp/b" settings | jq -e --argjson paused "$1" '(.reorder_paused // false)==$paused' >/dev/null
}
fixture
order "$a" "$b" "$c"
enter "$b"
order "$b" "$a" "$c"
enter "$a"
enter "$a"
order "$a" "$b" "$c"
# A sentinel sent after both Enter events proves neither was lost or doubled.
rx "do" -s "$sid" -b "$a" --for 8s --fail-fast -e '
  local p={session_id=rex.args.session,block_id=rex.args.block}
  local function check()
    local screen=rex.block.call("com.superlogical.terminal","format",p).content
    if screen:find("seen 3 end",1,true) then print("once");rex.stop() end
  end
  rex.on("block_event",function(_,ev)
    if ev.block_id==p.block_id and ev.name=="bell" then check() end
  end)
  assert(rex.call("session.attach",{session_id=p.session_id}))
  assert(rex.block.call("com.superlogical.terminal","input",
    {session_id=p.session_id,block_id=p.block_id,parts={{text="end\r"}}}))
  check()
' session="$sid" block="$a" |grep -qx once
toggle true
enter "$b"
order "$a" "$b" "$c"
rx session kill "$sid" >/dev/null
stop
start
fixture
enter "$b"
order "$a" "$b" "$c"
toggle false
order "$b" "$a" "$c"
rx config reload >/dev/null
enter "$c"
order "$c" "$b" "$a"
echo "continuous tab sorting passed"
