package.path = "lua/?.lua;" .. package.path
local actions, keys = {}, {}
rex = {
  action = function(action)
    assert(not actions[action.name])
    actions[action.name] = action.run
  end,
  bind = function(key, action)
    assert(not keys[key])
    keys[key] = action
  end,
}
local bront = require("bront")
assert(not next(actions))
bront.setup{ launch=false, grep=false, navigation=false, recover=false, reorder=false, cleanup=false, inspect=false }
assert(not next(actions) and not next(keys))
bront.setup{}
assert(actions.bront_inspect)
assert(actions.bront_close_empty and actions.bront_split and actions.bront_tab and actions.bront_back and actions.bront_forward and actions.bront_grep)
assert(not actions.bront_reorder and not actions.bront_audit and not next(keys))
actions = {}
bront.setup{
  binary = "/path with space/bront",
  launch=false, navigation=false, recover=true, grep={key="ctrl+b>/", provider="conversation-source"},
  reorder={input_keys={"enter"}},
}
assert(not actions.bront_split and not actions.bront_back)
assert(actions.bront_reorder and actions.bront_audit and keys.enter and keys["ctrl+b>/"]=="bront_grep")
rex.call = function(method,args)
  assert(method=="target.resolve" and args.queries[1]=="block:1")
  return {results={{target={window_id="window:2"}}}}
end
rex.layout = {block = function(b) return b end}
rex.session = {new_layer = function(l) return l end}
local layer = actions.bront_grep{session_id="session:1", block_id="block:1",client_id="client:2"}
assert(layer.window_id=="window:2")
assert(layer.layout.options.exit.on_completion and layer.layout.options.exit.quick_exit_threshold_ms==0)
assert(table.concat(layer.layout.options.command,"|")=="/path with space/bront|grep|--pick|--dismiss-on-blur|--origin-session|session:1|--client|client:2|--provider|conversation-source")

-- The launcher shares reorder's observations without installing new bindings.
local function launch()
  return actions.bront_grep{session_id="session:1",block_id="block:1"}.layout.options.command
end
local function observe(id)
  assert(keys.enter({block_id=id}, {text="private input"}) == false)
end
observe("block:1")
observe("block:2")
observe("block:1")
local cmd = launch()
assert(cmd[#cmd] == "--input-order=block:1,block:2")
for i=1,600 do observe("block:"..string.rep("a",36)..i) end
local snapshot = launch()
assert(#snapshot[#snapshot] <= 12288 + #"--input-order=")
assert(snapshot[#snapshot]:find("600,",1,true))
assert(not snapshot[#snapshot]:find("block:1,",1,true))

actions, keys = {}, {}
bront.setup{grep={sort="recent", order="newest"}, reorder=false}
local args = table.concat(launch(),"|")
assert(args:find("--sort=recent|--order=newest",1,true))
assert(not keys.enter and not args:find("input-order",1,true))
for _, bad in ipairs({{sort="newest"}, {order="recent"}, {order=true}, {sort=0}}) do
  actions, keys = {}, {}
  assert(not pcall(bront.setup, {grep=bad}))
end
print("module configuration tests passed")
