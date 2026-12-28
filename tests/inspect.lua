local setup = dofile("lua/bront/inspect.lua")
local action, choice, shown, reads, commands, change, result, process
local fg = {name="tool", pid=42, script="/tmp/a b", cwd="/work", path="/bin/tool"}
local ctx = {session_id="s", block_id="b"}
local platform = "darwin_arm64"
local function reset()
  choice, shown, reads, commands, change = "reveal", nil, 0, 0, nil
  result = {ok=true, output="BEGIN74 6f 6f 6c\n20 1b 0aEND"}
  process = {foreground=fg, child={name="sh",pid=1}}
end
rex = {
  action=function(a) action=a end,
  call=function(name) assert(name=="server.version") return {platform=platform} end,
  block={call=function(creator, method, scope)
    assert(creator=="com.superlogical.terminal" and method=="process")
    assert(scope.session_id=="s" and scope.block_id=="b")
    reads=reads+1
    if reads==change then return {foreground={name="tool",pid=43}} end
    return process
  end},
  exec={session=function(argv)
    commands=commands+1
    if platform=="windows_amd64" then assert(argv[5]:find("ProcessId=42",1,true))
    else assert(argv[5]=="42") end
    return result
  end},
  ui={
    pick=function(p)
      assert(p.title=="tool · PID 42" and p.items[1].id=="reveal")
      assert(p.items[2].subtitle=="/tmp/a b")
      return choice, "cancelled"
    end,
    input=function(o) shown=o.value return "edited" end,
  },
}
setup({})
for _, os in ipairs({"linux_amd64","darwin_arm64","windows_amd64"}) do
  platform=os
  reset()
  assert(action.run(ctx)==nil and shown=="tool \\x1b\\n" and commands==1 and reads==3)
end
reset()
choice=nil
action.run(ctx)
assert(not shown and commands==0)
choice="cwd"
action.run(ctx)
assert(shown=="/work" and commands==0)
for _, stage in ipairs({2,3}) do
  reset()
  change=stage
  assert(not pcall(action.run,ctx) and not shown and commands==stage-2)
end
for _, bad in ipairs({{ok=false,output="secret"},{ok=true,output="BEGIN00END",truncated=true},
                      {ok=true,output="00END"},{ok=true,output="BEGIN0END"}}) do
  reset()
  result=bad
  local ok, err=pcall(action.run,ctx)
  assert(not ok and not shown and not err:find("secret"))
end
for _, p in ipairs({{child=fg},{last_exit={exit_code=0}},false}) do
  reset()
  process=p
  assert(not pcall(action.run,ctx) and commands==0)
end
print("command inspection passed")
