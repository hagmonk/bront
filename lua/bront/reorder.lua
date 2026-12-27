-- Rank windows by the latest observed key in any of their live panes.
-- No clock, key payloads, background process or focus tracking needed.
return function(opts)
  local sequence, latest = 0, opts.latest or {}
  local paused = opts.paused == true

  -- Moving just the input tab preserves the relative order of all others.
  -- Use the block that received the key, even with another client focused.
  local function promote(session, block)
    local view = assert(rex.call("session.view", {session_id=session}))
    local tabs = view.windows or {}
    if #tabs < 2 then return end
    for i, tab in ipairs(tabs) do
      for _, layer in ipairs(tab.layers or {}) do
        for _, pane in ipairs(layer.blocks or {}) do
          if pane.block_id == block then
            if i > 1 then
              assert(rex.call("session.move_window", {
                session_id=session, window_id=tab.window_id, before_window_id=tabs[1].window_id,
              }))
            end
            return
          end
        end
      end
    end
  end

  -- A paused or interrupted session needs a full pass before incremental
  -- moves are sufficient again. Never enumerate or reorder other sessions.
  local pending = {}
  local function reorder(ctx)
    local session = assert(ctx.session_id, "Select a session first")
    local function windows()
      local view = assert(rex.call("session.view", { session_id = session }))
      return view.windows or {}
    end
    local desired, order = {}, {}
    for i, window in ipairs(windows()) do
      local last = 0
      for _, layer in ipairs(window.layers or {}) do
        for _, block in ipairs(layer.blocks or {}) do
          last = math.max(last, latest[block.block_id] or 0)
        end
      end
      order[i] = window.window_id
      desired[i] = { id = window.window_id, last = last, index = i }
    end
    table.sort(desired, function(a, b)
      if a.last == b.last then return a.index < b.index end
      return a.last > b.last
    end)
    local moved = 0
    for i, item in ipairs(desired) do
      if item.last == 0 then break end
      if order[i] ~= item.id then
        assert(rex.call("session.move_window", {
          session_id = session, window_id = item.id, before_window_id = order[i],
        }))
        local j = i + 1
        while order[j] ~= item.id do j = j + 1 end
        table.remove(order, j)
        table.insert(order, i, item.id)
        moved = moved + 1
      end
    end
    if moved > 0 then
      local current = windows()
      assert(#current == #desired, "Tabs changed during reorder. Automatic sorting is active.")
      for i, w in ipairs(current) do
        assert(w.window_id == desired[i].id, "Tab order changed during reorder. Automatic sorting is active.")
      end
    end
    pending[session] = nil
    return { moved = moved }
  end
  local function observe(ctx)
    if ctx.block_id then
      sequence = sequence + 1
      latest[ctx.block_id] = sequence
      -- A concurrent close or transfer must never swallow the user's input.
      local session = ctx.session_id
      if session then
        if paused then
          pending[session] = true
        elseif pending[session] then
          pcall(reorder, ctx)
        elseif not pcall(promote, session, ctx.block_id) then
          pending[session] = true
        end
      end
    end
    return false -- allow Rex to continue normal key dispatch exactly once
  end
  for _, key in ipairs(opts.input_keys or {}) do rex.bind(key, observe) end

  local function toggle(ctx)
    local next_paused = not paused
    if opts.config_path then
      local command = require("bront.command")(opts, "reorder-mode", "--config",
        opts.config_path, next_paused and "pause" or "resume")
      local result, err = rex.exec(command, {timeout=20})
      assert(result, err)
      assert(result.ok, result.stderr)
    end
    paused = next_paused
    local result = {moved=0}
    if not paused and ctx.session_id then result = reorder(ctx) end
    result.paused = paused
    return result
  end
  rex.action{ name = "bront_reorder", title = "Bront · Toggle automatic tab sorting",
              keywords = "sort tabs by recent input pause resume", run = toggle }
  if opts.reorder_key then rex.bind(opts.reorder_key, "bront_reorder") end
end
