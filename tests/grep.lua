local picker = { block_id = "p", label = "Bront search", creator_name = "com.superlogical.terminal" }
local layer = { kind = "floating", blocks = { picker } }
local window = { window_id = "w", focused_block_id = "p", layers = { layer } }
local view = { session_id = "s", active_window_id = "w", windows = { window } }
local check, stopped, output
rex = {
  args = {session = "s", block = "p"},
  on = function(name, fn)
    assert(name == "session_view_changed")
    check = fn
  end,
  call = function(method, args)
    assert(check and method == "session.attach" and args.session_id == "s")
    return {view = view}
  end,
  stop = function() stopped = true end,
}
local stdout = io.stdout
io.stdout = {write = function(_, text) output = text end}
dofile("internal/grep/dismiss.lua")
check()
assert(not stopped and not output)

-- An adjacent split gains focus. The watcher exits without closing the layer.
layer.blocks[2] = {block_id = "other"}
window.focused_block_id = "other"
check()
assert(stopped and output == "dismiss")

-- Ignore stale IDs, ordinary terminals, and a moved or detached picker.
stopped, output = nil, nil
layer.kind = "tiled"
assert(not pcall(check))
layer.kind = "floating"
picker.label = "shell"
assert(not pcall(check))
picker.label = "Bront search"
picker.block_id = "replacement"
assert(not pcall(check))
assert(not stopped and not output)

-- Changing tabs before the watcher starts must be detected immediately.
picker.block_id, window.focused_block_id = "p", "p"
view.active_window_id = "other"
dofile("internal/grep/dismiss.lua")
assert(stopped and output == "dismiss")
io.stdout = stdout
print("picker dismissal tests passed")
