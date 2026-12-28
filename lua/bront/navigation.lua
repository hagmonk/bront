-- A trail is private to one Rex client. Window IDs survive tab transfers
-- and the closure of individual splits. A session ID alone can go stale.
local function resolve(kind, id)
  local result = assert(rex.call("target.resolve", { kinds = { kind }, queries = { id } }))
  local entry = assert(result.results[1], "Missing Rex lookup result")
  if entry.status == "not_found" then return nil end
  return assert(entry.target, "Cannot resolve " .. kind)
end

local function focus(place, restore_block)
  local target = resolve("window", place.window_id)
  if not target then return false end
  place.session_id = target.session_id

  -- A reverse step over an older pane in a visited tab can change that
  -- tab's focused pane. Restore it only if it still lives in the same tab.
  if restore_block then
    local block = resolve("block", place.block_id)
    if block and block.window_id == place.window_id then
      local ok, err = rex.call("session.focus_block", {
        session_id = place.session_id, block_id = place.block_id,
      })
      if ok then return true end
      local current = resolve("block", place.block_id)
      if current and current.window_id == place.window_id then error(err, 0) end
    end
  end
  local ok, err = rex.call("session.focus_window", {
    session_id = place.session_id, window_id = place.window_id,
  })
  if ok then return true end
  -- The tab could have closed after the lookup. Preserve unrelated errors.
  if resolve("window", place.window_id) then error(err, 0) end
  return false
end

local function show(ctx, place)
  if ctx.client_id then
    rex.client.queue("session.select", { session_id = place.session_id, window_id = place.window_id })
  end
  return { session_id = place.session_id, window_id = place.window_id }
end

-- Older Rex servers register only the original name. A reverse step
-- changes focus, so never retry a timeout or an ambiguous failure.
local function reverse(trail, window)
  local args = {not_window_id=window, cursor=trail.cursor}
  local method = trail.method or "server.focus_history.reverse"
  local result, err = rex.call(method, args)
  if not result and not trail.method and
     tostring(err):find('no handler for method "server.focus_history.reverse"', 1, true) then
    trail.method = "focus_history.reverse"
    return rex.call(trail.method, args)
  end
  return result, err
end

local function step(ctx, trail, direction)
  local places = trail.places
  -- A saved session may have been deleted since the last button press.
  -- Remove just that stop and keep looking in the same direction.
  while places[trail.index + direction] do
    local i = trail.index + direction
    if focus(places[i]) then
      trail.index = i
      return show(ctx, places[i])
    end
    table.remove(places, i)
    if direction < 0 then trail.index = trail.index - 1 end
  end
  if direction < 0 then return end

  local seen = {}
  for _, place in ipairs(places) do seen[place.window_id] = true end
  local here = places[trail.index]
  local found, skipped, failure
  -- Rex exposes history only through a mutating reverse step. Bound work
  -- per invocation and retain the cursor even when all entries are repeats.
  for _ = 1, 256 do
    local result, err = reverse(trail, here.window_id)
    if not result then failure = err; break end
    if not result.reversed then break end
    if result.cursor == trail.cursor then
      failure = "Rex focus history cursor did not advance"
      skipped = true
      break
    end
    trail.cursor = result.cursor
    if not seen[result.window_id] then
      found = result
      break
    end
    skipped = true
  end

  if skipped then
    for _, place in ipairs(places) do focus(place, true) end
    if found and not focus(found, true) then found = nil end
  end
  if failure then error(failure, 0) end
  if not found then return end
  table.insert(places, found)
  trail.index = #places
  return show(ctx, found)
end

-- Only the desktop client knows which host the user visited last.
-- Inspect the invoking client locally, before looking up any remote IDs.
local function navigate(ctx, direction)
  if not ctx.client_id or not rex.client.inspect then return false end
  local client = rex.client.inspect{client_id=ctx.client_id}
  local name = direction == 1 and "client.navigate.back" or "client.navigate.forward"
  for _, action in ipairs(client and client.actions or {}) do
    if action.name == name then
      rex.client.queue(name)
      return true
    end
  end
  return false
end

return function(opts)
  local trails = {}
  local function go(ctx, direction)
    local key = ctx.client_id or "local"
    local trail = trails[key]
    local remote = ctx.server and ctx.server ~= ""
    -- A native Back can land on the local host. Its matching Forward
    -- must use the same client history, and vice versa.
    if (remote or (trail and trail.undo == direction)) and navigate(ctx, direction) then
      trails[key] = {undo=-direction}
      return
    end
    local here = resolve("block", assert(ctx.block_id, "Select a pane first"))
    if not here or not here.window_id then return end
    if not trail or not trail.places or trail.server ~= ctx.server or
       trail.places[trail.index].window_id ~= here.window_id then
      trail = { places = { here }, index = 1, server = ctx.server }
      trails[key] = trail
    else
      -- An intra-tab split change keeps the user's forward path intact.
      trail.places[trail.index] = here
    end
    return step(ctx, trail, direction)
  end
  rex.action{ name = "bront_back", title = "Bront: Previous Tab or Session",
    run = function(ctx) return go(ctx, 1) end }
  rex.action{ name = "bront_forward", title = "Bront: Next Tab or Session",
    run = function(ctx) return go(ctx, -1) end }
  if opts.back_key then rex.bind(opts.back_key, "bront_back") end
  if opts.forward_key then rex.bind(opts.forward_key, "bront_forward") end
end
