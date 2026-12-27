local setup = dofile("lua/bront/reorder.lua")
local bindings, reorder, moves, fail = {}, nil, 0
local function tab(id, split)
  return {window_id=id, layers={{blocks={{block_id=id}}}, {blocks=split and {{block_id=split}} or {}}}}
end
local tabs = {tab("A"), tab("B", "b2"), tab("C"), tab("D")}
local function ids()
  local values = {}
  for _, w in ipairs(tabs) do values[#values+1] = w.window_id end
  return table.concat(values)
end
rex = {
  bind = function(key, fn) bindings[key] = fn end,
  action = function(action)
    assert(action.name == "bront_reorder")
    reorder = function() return action.run({session_id="one"}) end
  end,
  call = function(method, args)
    assert(args.session_id == "one")
    if method == "session.view" then return {windows=tabs} end
    assert(method == "session.move_window")
    if fail then return nil, "not_found" end
    local at, before
    for i,w in ipairs(tabs) do
      if w.window_id == args.window_id then at = i end
      if w.window_id == args.before_window_id then before = i end
    end
    assert(at and before and at > before)
    table.insert(tabs, before, table.remove(tabs, at))
    moves = moves + 1
    return {revision=moves}
  end,
}
setup({})
assert(next(bindings) == nil)
setup({input_keys={"enter", "ctrl+d"}, reorder_key="ctrl+shift+o"})
assert(bindings["ctrl+shift+o"] == "bront_reorder")
local function press(block, key)
  local event = setmetatable({}, {__index=function() error("inspected key payload") end})
  assert(bindings[key or "enter"]({session_id="one",block_id=block}, event) == false)
end
press("B")
assert(ids()=="BACD" and moves==1)
press("B")
assert(moves==1)
press("D")
assert(ids()=="DBAC" and moves==2)
press("b2", "ctrl+d")
press("unknown")
assert(ids()=="BDAC" and moves==3)
assert(reorder().paused)
press("A")
press("C")
assert(ids()=="BDAC" and moves==3)
local resumed = reorder()
assert(not resumed.paused and resumed.moved==2 and ids()=="CABD")
fail = true
press("B")
assert(ids()=="CABD")
fail = false
press("A")
assert(ids()=="ABCD") -- missed B was recovered behind the new A
press("B")
assert(ids()=="BACD")
table.remove(tabs, 1)
press("D")
assert(ids()=="DAC")
-- A key with a stale session or a failed view lookup still reaches Rex.
assert(bindings.enter({session_id="gone",block_id="A"})==false)
assert(ids()=="DAC")
-- A failed preference update cannot change the active mode.
package.path = "lua/?.lua;" .. package.path
setup({input_keys={"enter"}, config_path="/example/init.lua", binary="bront"})
rex.exec=function() return {ok=false, stderr="write failed"} end
assert(not pcall(reorder))
press("C")
assert(ids()=="CDA")
print("automatic reorder tests passed")
