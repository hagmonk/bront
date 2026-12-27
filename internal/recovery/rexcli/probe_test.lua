-- Run from the checkout root with lua internal/recovery/rexcli/probe_test.lua.
local here = "internal/recovery/rexcli/"
local principal = {kind="peer", transport="unix"}
local block = {creator_name="com.superlogical.terminal", block_id="b", host_id="local"}
local proc = {foreground={pid=2,name="pi",cwd="/src"}, child={pid=1}}
local record = {chosen=true,trusted=true,owner=proc.foreground,
                command={"pi","--session","example","do-not-copy"},env={"SECRET=hidden"}}
local records = {record}
local observed, writes = 0, 0
rex = {
  args={},
  call=function(method)
    if method == "server.whoami" then return {principal=principal} end
    if method == "server.status" then return {instance_id="i",host_id="local"} end
    if method == "session.list" then return {sessions={{session_id="s"}}} end
    if method == "session.attach" then return {view={windows={{layers={{blocks={block}}}}}}} end
    error(method)
  end,
  block={call=function(_, method)
    observed = observed + 1
    if method == "process" then return proc end
    if method == "title" then return {title="example"} end
    if method == "program_resume_records" then return {records=records} end
    if method == "write" then writes=writes+1; return {bytes_written=1} end
    error(method)
  end},
}
local probe = assert(loadfile(here .. "probe.lua"))
local p = probe().panes[1]
assert(p.native and p.agent=="pi" and p.id=="example" and not p.command and not p.env)
rex.args.dispatch={session_id="s",block_id="b",instance_id="i",pid=2,name="bash",cwd="/src",child=1,data="x"}
assert(not pcall(probe))
records = {}
proc.foreground.name = "bash"
observed = 0
for _, peer in ipairs({{"anonymous","tcp"},{"tailscale","tailscale"},{"peer","named_pipe"}}) do
  principal = {kind=peer[1],transport=peer[2]}
  assert(not pcall(probe) and writes==0 and observed==0)
end
principal = {kind="windows_peer",transport="named_pipe"}
block.host_id = "remote"
assert(not pcall(probe) and writes==0 and observed==0)
block.host_id = "local"
block.host = "other"
assert(not pcall(probe) and writes==0 and observed==0)
block.host = nil
assert(probe().bytes_written==1 and writes==1)
local handlers, count = {}, 0
rex.on = function(name,handler) handlers[name]=handler end
rex.json = {encode=function() count=count+1; return "" end}
dofile(here .. "watch.lua")
local change = handlers["terminal.title_changed"]
change({block_id="b"},{title="⠃ example"})
change({block_id="b"},{title="⠋ example"})
change({block_id="b"},{title="⠋ changed"})
assert(count==3) -- ready + two distinct titles
