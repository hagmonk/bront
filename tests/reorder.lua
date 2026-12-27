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
assert(reorder().moved == 0)
local function press(block, key)
  local event = setmetatable({}, {__index=function() error("inspected key payload") end})
  assert(bindings[key or "enter"]({block_id=block}, event) == false)
end
press("B")
press("D")
press("b2", "ctrl+d")
press("unknown")
assert(ids() == "ABCD" and moves == 0)
assert(reorder().moved == 2 and ids() == "BDAC")
assert(reorder().moved == 0 and moves == 2)
press("C")
fail = true
local ok, err = pcall(reorder)
assert(not ok and string.find(err, "not_found"))
fail = false
assert(reorder().moved == 1 and ids() == "CBDA")
table.remove(tabs, 1)
press("D")
assert(reorder().moved == 1 and ids() == "DBA")
