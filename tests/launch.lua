-- Run from the project root with lua tests/launch.lua. No real terminal calls.
package.path = "lua/?.lua;" .. package.path
local setup = dofile("lua/bront/launch.lua")
local actions, keys = {}, {}
local ctx = { client_id = "client:source", session_id = "session:source", block_id = "block:source" }
local id = "01234567-89ab-4def-82ab-0123456789ab"
local cwd = [[C:\project with spaces\example]]
local fg, parent, identity, choose, seen, change
local child = "98765432-10ab-49ab-8def-0123456789ab"
local forked, failure, creations = child, nil, 0
local focused, queued, calls, subtitle, desktop
local function result(kind)
  return function(args)
    assert(args.session_id == ctx.session_id)
    assert(args.focus == (kind == "split" or not desktop) and args.layout.options.cwd == cwd)
    if kind == "split" then assert(args.anchor_id == ctx.block_id) end
    creations = creations + 1
    if failure == "create" then error("disconnected") end
    args.kind = kind
    args.block_ids = {"block:new"}
    if kind == "tab" then args.window_id = "window:new" end
    return args
  end
end
rex = {
  call = function(method, args)
    if method=="session.focus_block" then
      assert(args.session_id==ctx.session_id and args.block_id=="block:new")
      focused = args.block_id
      return {revision=2}
    end
    assert(method=="target.resolve" and args.queries[1]==focused and args.scope.session==ctx.session_id)
    return {results={{target={session_id=ctx.session_id,block_id=focused,window_id="window:split"}}}}
  end,
  client = {queue=function(action,args)
    assert(action=="session.select" and args.session_id==ctx.session_id)
    queued, calls=args.window_id,calls+1
  end},
  action = function(action) actions[action.name] = action.run end,
  bind = function(key, action) keys[key] = action end,
  session = {new_split = result("split"), new_window = result("tab")},
  exec = function(argv)
    if argv[2]=="fork" then
      assert(table.concat(argv,"|")=="bront|fork|--agent|" .. identity.agent .. "|--parent|" .. identity.id .. "|--cwd|" .. cwd)
      if failure == "acp" then return {ok=false,stderr="ACP rejected"} end
      return {ok=true, stdout="child"}
    end
    assert(table.concat(argv, " ") == "bront identify --session session:source --block block:source")
    if identity then return {ok = true, stdout = "identity"} end
    return nil, "not installed"
  end,
  json = { decode = function(value)
    if value=="child" then return {id=forked} end
    return identity
  end },
  layout = {block = function(args) return args end},
  ui = {
    pick = function(args)
      seen = {}
      for _, item in ipairs(args.items) do
        assert(not seen[item.id])
        seen[item.id] = item.title
        if item.id == "same" then subtitle = item.subtitle end
      end
      if change then change() end
      if choose then
        assert(seen[choose], "missing choice " .. choose)
        return choose
      end
      return nil, "cancelled"
    end,
  },
  block = {call = function(creator, method, args)
    assert(creator == "com.superlogical.terminal")
    assert(args.session_id == ctx.session_id and args.block_id == ctx.block_id)
    if method == "process" then return {foreground = fg, ancestors = {parent}} end
    if method == "size" then return {columns = 80, rows = 50} end
    error("launcher must never write to the parent terminal: " .. method)
  end},
}
setup{binary = "bront"}
assert(next(keys) == nil)
setup{
  binary = "bront", split_key = "cmd+enter", tab_key = "cmd+t",
  programs = {{
    title = "Editor", command = {"editor"},
    match = function(source) return source.foreground.name == "editor" end,
    fork = function(source) return {"editor", "clone", source.cwd} end,
  }, {
    title = "Other", fork = {"other", "clone"},
  }},
}
assert(keys["cmd+enter"] == "bront_split" and keys["cmd+t"] == "bront_tab")

local function run(name, selection, agent, conversation, tab)
  fg = {name = name, pid = 7, cwd = cwd}
  identity = agent and {agent = agent, id = conversation}
  choose = selection
  focused, queued, calls = nil, nil, 0
  local r = actions[tab and "bront_tab" or "bront_split"](ctx)
  if r and r.kind then
    if tab and desktop then assert(not focused) else assert(focused=="block:new") end
    if ctx.client_id then
      assert(calls==1 and queued==(tab and "window:new" or "window:split"))
    else
      assert(calls==0)
    end
  else
    assert(not focused and not queued)
  end
  return r
end
local function command(r) return table.concat(r.layout.options.command, " ") end
-- Fork only the source conversation, in both launchers. Fresh starts
-- for other agents remain available even from an ordinary shell.
for _, tab in ipairs({false, true}) do
  for _, agent in ipairs({"codex", "claude", "pi", "hermes", "agy", "sh"}) do
    run(agent, nil, agent, id, tab)
    assert((seen.fork ~= nil) == (agent ~= "sh") and not seen.draft)
    assert(seen.shell and seen.run == "Run command…")
    for _, name in ipairs({"codex", "claude", "pi", "hermes", "agy"}) do
      assert(seen[name == agent and "same" or name])
    end
    for key, title in pairs(seen) do
      assert(not key:match("^pick_") and not key:match("^custom_fork_"), title)
    end
    if agent == "codex" then assert(seen.fork == "Fork this Codex conversation") end
  end
end
local a = run("codex.exe", "fork", "codex", id)
assert(command(a) == "codex fork " .. id and a.kind == "split" and a.direction == "vertical")
local b = run("claude", "fork", "claude", id, true)
assert(command(b) == "claude --fork-session --resume " .. id and b.kind == "tab")
assert(command(run("PI.CMD", "fork", "pi", id)) == "pi --fork " .. id)
assert(command(run("pi", "same")) == "pi" and not seen.fork)
assert(run("sh", "shell").layout.options.command == nil)
assert(run("codex", nil, "codex", "--last") == nil and not seen.fork)
assert(run("codex", nil, "claude", id) == nil and not seen.fork)
assert(run("sh") == nil and seen.custom_1 and not seen.custom_fork_1)
assert(run("editor", "custom_fork_1").layout.options.command[3] == cwd)

for _,tab in ipairs({false,true}) do
  local a = run("agy","fork","agy",id,tab)
  assert(seen.fork=="Fork this Antigravity conversation")
  assert(command(a)=="agy --conversation "..child and a.kind==(tab and "tab" or "split"))
  forked = "local-" .. string.rep("a",64)
  assert(command(run("hermes-tui","fork","hermes","20261227_013600_user",tab))=="hermes --resume "..forked)
  forked=child
end
assert(run("agy")==nil and not seen.fork)
assert(subtitle:find("Fork unavailable",1,true))
assert(run("hermes",nil,"hermes","latest")==nil and not seen.fork)
local previous=creations
for _,bad in ipairs({id,id:upper(),"--help",""}) do
  forked=bad
  assert(not pcall(run,"agy","fork","agy",id))
end
forked=child
failure="acp"
assert(not pcall(run,"agy","fork","agy",id))
assert(creations==previous)
failure="create"
local ok,why=pcall(run,"agy","fork","agy",id)
assert(not ok and tostring(why):find(child,1,true))
failure=nil
change = function() fg.name = "sh" end
assert(not pcall(run, "editor", "custom_fork_1"))
change = function() fg = {name = "sh", pid = 8, cwd = cwd} end
assert(not pcall(run, "agy", "fork", "agy", id))
change = function() identity = {agent = "pi", id = "different"} end
assert(not pcall(run, "pi", "fork", "pi", id))
-- A string or a truthy table must never opt a user in by accident.
assert(not pcall(setup, {binary = "bront", yolo = "false"}))
change = nil
setup{binary = "bront", yolo = true, programs = {{title="Custom", command={"codex","--help"}}}}
-- Native clients must still have a real activation left to perform after
-- the picker returns. Other clients need server-side activation.
rex.client.inspect = function(args)
  assert(args.client_id==ctx.client_id)
  return {actions={{name="session.select"}}}
end
desktop = true
local flags = {
  codex = " --dangerously-bypass-approvals-and-sandbox",
  claude = " --dangerously-skip-permissions",
  hermes = " --yolo",
  agy = " --dangerously-skip-permissions",
  pi = "",
}
for _, tab in ipairs({false,true}) do
  for agent, flag in pairs(flags) do
    assert(command(run("sh", agent, nil, nil, tab)) == agent .. flag)
    assert(command(run(agent, "same", agent, id, tab)) == agent .. flag)
  end
  assert(command(run("codex", "fork", "codex", id, tab)) == "codex fork" .. flags.codex .. " " .. id)
  assert(command(run("claude", "fork", "claude", id, tab)) == "claude" .. flags.claude .. " --fork-session --resume " .. id)
  assert(command(run("pi", "fork", "pi", id, tab)) == "pi --fork " .. id)
  assert(command(run("sh", "custom_1", nil, nil, tab)) == "codex --help")
  assert(run("sh", "shell", nil, nil, tab).layout.options.command == nil)
end
assert(command(run("agy","fork","agy",id))=="agy --dangerously-skip-permissions --conversation "..child)
assert(command(run("hermes","fork","hermes",id))=="hermes --yolo --resume "..child)
-- A typed line belongs only to the new interactive shell, even with yolo on.
for _,tab in ipairs({false,true}) do
  local line = [[printf '%s' "a b" | grep 'a b' && echo "$PWD"]]
  rex.ui.input = function(args)
    assert(args.confirm=="Run" and args.title:find(tab and "tab" or "split"))
    return line
  end
  local created = run("codex","run","codex",id,tab)
  local options = created.layout.options
  assert(created.kind==(tab and "tab" or "split"))
  assert(options.initial_input==line.."\r" and not options.command and not created.layout.label)
  local count=creations
  for _,input in ipairs({"", "  ", false}) do
    rex.ui.input=function() return input or nil, "cancelled" end
    assert(not run("sh","run",nil,nil,tab))
  end
  for _,input in ipairs({"echo one\necho two","echo\r","a\27[A"}) do
    rex.ui.input=function() return input end
    assert(not pcall(run,"sh","run",nil,nil,tab))
  end
  assert(creations==count)
end
setup{binary = "bront", yolo = false}
assert(command(run("sh","codex")) == "codex")
assert(command(run("codex", "fork", "codex", id)) == "codex fork " .. id)
assert(command(run("claude", "fork", "claude", id)) == "claude --fork-session --resume " .. id)
desktop = false
rex.client.inspect = function() return {actions={{name="client.tab.goto"}}} end
assert(run("sh","shell",nil,nil,true).focus)
rex.client.inspect = function() error("client unavailable") end
assert(run("sh","shell",nil,nil,true).focus)
ctx.client_id = nil
assert(run("sh","shell",nil,nil,true).focus)
assert(run("sh","shell").kind=="split")
print("launch tests passed")
