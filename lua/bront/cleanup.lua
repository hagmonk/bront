-- A session can own running blocks even when it has no windows. Only a
-- successful, explicitly empty list_blocks response establishes emptiness.
local function inspect(id, previous)
  local target = {session_id=id}
  local view, err = rex.call("session.view", target)
  if not view then return nil, err or "Session unavailable" end
  if view.session_id ~= id or type(view.revision) ~= "number" then
    return nil, "Incomplete session view"
  end
  if view.active_window_id or (view.windows ~= nil and
     (type(view.windows) ~= "table" or next(view.windows))) then return nil end
  local label = view.label or ""
  if previous and (previous.revision ~= view.revision or previous.label ~= label) then
    return nil, "Session changed"
  end
  local result, why = rex.call("session.list_blocks", target)
  if not result or type(result.blocks) ~= "table" then
    return nil, why or "Block list unavailable"
  end
  if next(result.blocks) then return nil end
  return {session_id=id, label=label, revision=view.revision}
end

local function pick(options)
  local value, why, detail = rex.ui.pick(options)
  if value == nil and why ~= "cancelled" and why ~= "timeout" then
    error(detail or why or "Picker unavailable", 0)
  end
  return value
end

local function cleanup(_, args)
  local sessions = assert(rex.call("session.list", {}))
  local candidates, by_id, skipped = {}, {}, 0
  for _, s in ipairs(sessions.sessions or {}) do
    local entry, err = inspect(s.session_id)
    if entry then
      candidates[#candidates+1] = entry
      by_id[entry.session_id] = entry
    elseif err then
      skipped = skipped + 1
    end
  end
  if args and args.preview == true then
    return {count=#candidates, sessions=candidates, skipped=skipped}
  end

  local items = {}
  for _, entry in ipairs(candidates) do
    items[#items+1] = {
      id=entry.session_id, selected=true, detail=entry.session_id:sub(-8),
      title=entry.label ~= "" and entry.label or "Untitled session",
    }
  end
  local title = #items == 0 and "No empty sessions" or "Close empty sessions"
  if skipped > 0 then title = title .. " · " .. skipped .. " unavailable" end
  if #items == 0 then
    pick{title=title, items={{id="ok", title="Done"}}}
    return {closed=0, skipped=skipped}
  end
  local selected = pick{title=title, multiple=true, confirm="Close selected", items=items}
  if not selected then return end

  local closed, problems = 0, {}
  for _, id in ipairs(selected) do
    local entry = by_id[id]
    if entry then
      by_id[id] = nil
      -- Never resolve labels, retry failures, or act on new sessions. Rex
      -- has no conditional destroy. Keep the last check adjacent to it.
      local empty, why = inspect(id, entry)
      local ok
      if empty then
        ok, why = rex.call("session.destroy", {session_id=id, undoable_for_secs=600})
      end
      if ok then
        closed = closed + 1
      else
        problems[#problems+1] = {id=id, title=entry.label, subtitle=why or "Session is no longer empty"}
      end
    end
  end
  if #problems > 0 then
    pick{title=closed .. " closed · " .. #problems .. " skipped", items=problems}
  end
  return {closed=closed, skipped=skipped+#problems}
end

return function(opts)
  rex.action{name="bront_close_empty", title="Bront · Close empty sessions…",
             keywords="cleanup unused sessions", run=cleanup}
  if opts.key then rex.bind(opts.key, "bront_close_empty") end
end
