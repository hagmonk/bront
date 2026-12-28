local setup = dofile("lua/bront/navigation.lua")
local actions, bindings, queued = {}, {}, {}
local places = {}
local function tab(window, session, block)
  local item = {window_id=window, session_id=session, block_id=block}
  places[window], places[block] = item, item
  return item
end
local a = tab("A", "one", "a")
local b = tab("B", "two", "b")
local c = tab("C", "one", "c")
local d = tab("D", "four", "d")
local history, calls, fail = { b, a, c, d }, 0
rex = {
  bind = function(key, fn) bindings[key] = fn end,
  action = function(action) actions[action.name] = action.run end,
  client = { queue = function(name, args)
    assert(name == "session.select")
    queued[#queued+1] = args
  end },
  call = function(method, args)
    if method == "target.resolve" then
      local result = places[args.queries[1]]
      return {results={{status=result and "resolved" or "not_found", target=result}}}
    elseif method == "server.focus_history.reverse" then
      assert(args.not_window_id)
      calls = calls + 1
      local i = (args.cursor or 0) + 1
      local p = history[i]
      if not p then return {reversed=false} end
      return {reversed=true, cursor=i, session_id=p.session_id, window_id=p.window_id, block_id=p.block_id}
    elseif method == "session.focus_window" or method == "session.focus_block" then
      if fail then return fail(args) end
      local p = assert(places[args.window_id or args.block_id])
      assert(p.session_id == args.session_id)
      return {revision=1}
    end
    error("Unexpected method " .. method)
  end,
}
setup({})
assert(next(bindings) == nil)
setup({ back_key="alt+cmd+[", forward_key="alt+cmd+]" })
assert(bindings["alt+cmd+["] == "bront_back")
assert(bindings["alt+cmd+]"] == "bront_forward")

local function expect(direction, from, to, client)
  local n = #queued
  local out = actions["bront_" .. direction]({
    session_id=from.session_id, block_id=from.block_id, client_id=client or "main",
  })
  if not to then
    assert(not out and #queued == n)
  else
    assert(out.window_id == to.window_id and out.session_id == to.session_id)
    assert(#queued == n+1 and queued[n+1].window_id == to.window_id)
  end
end

expect("back", a, b)
expect("back", b, c) -- older stop in A skipped
assert(calls == 3)
expect("forward", c, nil, "second") -- isolated clients
local split = tab("C", "one", "c2")
places.b, places.B = nil, nil -- whole session deleted
expect("forward", split, a) -- split change preserves the forward trail
local moved = tab("C", "moved", "new") -- tab transferred and old pane closed
places.c2 = nil
expect("back", a, moved)
expect("back", moved, d)
expect("forward", d, moved)
expect("forward", moved, a)
fail = function(args)
  assert(args.window_id == "C")
  places.C = nil -- closed between lookup and focus
  return nil, "not_found"
end
local once = fail
fail = function(args) fail = nil; return once(args) end
expect("back", a, d)
fail = function() return nil, "permission denied" end
local ok, err = pcall(expect, "forward", d, a)
assert(not ok and string.find(err, "permission denied"))
fail = nil
expect("forward", d, a) -- transient errors preserve history
history = { a }
expect("back", d, a, "unrelated") -- independent cursor on another client

-- With no desktop history, older servers expose the same cursor under
-- the original name. A timeout might have moved focus and must not retry.
local call, legacy, modern, problem = rex.call, 0, 0
rex.call=function(method,args)
  if method=="server.focus_history.reverse" then
    modern=modern+1
    return nil, problem or 'netapi: no handler for method "server.focus_history.reverse"'
  end
  if method=="focus_history.reverse" then
    legacy=legacy+1
    return call("server.focus_history.reverse",args)
  end
  return call(method,args)
end
history={a,c,d}
expect("back",d,a,"legacy")
expect("back",a,c,"legacy")
assert(legacy==2 and modern==1)
problem="timeout"
ok,err=pcall(expect,"back",d,a,"unknown")
assert(not ok and err:find("timeout") and legacy==2 and modern==2)

-- The remote host has different history and could already be disconnected.
-- Neither the transfer nor its inverse should make a call to that host.
local client
rex.client.inspect=function(opts)
  assert(opts.client_id==client)
  return {actions={{name="client.navigate.back"},{name="client.navigate.forward"}}}
end
local native={}
local queue=rex.client.queue
rex.client.queue=function(name,args)
  if name=="session.select" then return queue(name,args) end
  native[#native+1]=name
end
local function navigate(id, server, action)
  client=id
  actions["bront_"..action]({client_id=id,server=server,block_id="a",session_id="one"})
  assert(native[#native]=="client.navigate."..action)
end
navigate("desktop","other","back")
expect("forward",a,nil,"independent")
navigate("desktop",nil,"forward")
navigate("desktop","third","forward")
navigate("desktop",nil,"back")
assert(#native==4 and modern==2 and legacy==2)
-- Continuing locally in the same direction restores distinct-tab navigation.
rex.call=call
history={d}
expect("back",a,d,"desktop")
assert(#native==4)
