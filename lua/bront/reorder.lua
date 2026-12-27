-- Rank windows by the latest observed key in any of their live panes.
-- No clock, key payloads, background process or focus tracking needed.
return function(opts)
  local sequence, latest = 0, opts.latest or {}
  local function observe(ctx)
    if ctx.block_id then
      sequence = sequence + 1
      latest[ctx.block_id] = sequence
    end
    return false -- allow Rex to continue normal key dispatch exactly once
  end
  for _, key in ipairs(opts.input_keys or {}) do rex.bind(key, observe) end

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
      assert(#current == #desired, "Tabs changed during reorder. Run the action again.")
      for i, w in ipairs(current) do
        assert(w.window_id == desired[i].id, "Tab order changed. Run the action again.")
      end
    end
    return { moved = moved }
  end
  rex.action{ name = "bront_reorder", title = "Bront: Sort Tabs by Recent Input", run = reorder }
  if opts.reorder_key then rex.bind(opts.reorder_key, "bront_reorder") end
end
