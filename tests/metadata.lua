-- The foreground process owns the title. Stale tasks sharing a pane
-- must never give it a higher search rank.
local terminal = "com.superlogical.terminal"
local owner = {name="editor", pid=42}
local title = {owner=owner, title="KiCad"}
local captured, status
local stdout = io.stdout
io.stdout = {write=function(_, pane) captured = pane end}
rex = {
  args = {},
  json = {encode=function(p) return p end},
  call = function(method)
    if method == "session.list" then return {sessions={{session_id="s"}}} end
    assert(method == "session.attach")
    local layer = {blocks={{creator_name=terminal, block_id="b"}}}
    return {view={windows={{label="work", layers={layer}}}}}
  end,
  block = {call=function(plugin, method, args)
    assert(plugin == terminal and args.session_id == "s" and args.block_id == "b")
    if method == "process" then return {foreground=owner} end
    if method == "program_status" then return status, "unavailable" end
    if method == "title" then return {title="shell"} end
    if method == "pwd" then return {pwd="/tmp/other"} end
    assert(method == "format")
    return {content="scrollback"}
  end},
}
local function check(records, want)
  status = records and {records=records}
  captured = nil
  dofile("internal/grep/capture.lua")
  assert(captured and not captured.error, captured and captured.error)
  assert(captured.title == "shell" and captured.cwd == "/tmp/other")
  assert(captured.program_title == want)
end
check(nil)
check({{title="unowned"}, {owner={name="old",pid=42},title="wrong name"},
  {owner={name="editor",pid=11},title="wrong pid"}, {owner=owner,title=" "}})
check({title, title}, "KiCad")
check({title, {owner=owner, title="different"}})
io.stdout = stdout
