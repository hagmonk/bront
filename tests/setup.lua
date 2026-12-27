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
bront.setup{ launch=false, grep=false, navigation=false, recover=false, reorder=false }
assert(not next(actions) and not next(keys))
bront.setup{}
assert(actions.bront_split and actions.bront_tab and actions.bront_back and actions.bront_forward and actions.bront_grep)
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
print("module configuration tests passed")
