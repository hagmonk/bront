local a = rex.args
local function check()
  local view = assert(rex.call("session.attach", {session_id = a.session})).view
  assert(view.session_id == a.session, "unexpected session")
  for _, w in ipairs(view.windows or {}) do
    for _, layer in ipairs(w.layers or {}) do
      for _, b in ipairs(layer.blocks or {}) do
        if b.block_id == a.block then
          assert(layer.kind == "floating" and b.label == "Bront search"
                 and b.creator_name == "com.superlogical.terminal", "unexpected picker")
          if (view.active_window_id and view.active_window_id ~= w.window_id)
              or (w.focused_block_id and w.focused_block_id ~= a.block) then
            io.stdout:write("dismiss")
            rex.stop()
          end
          return
        end
      end
    end
  end
  error("picker no longer placed")
end
rex.on("session_view_changed", check)
check()
