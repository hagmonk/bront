-- Only block IDs cross the process boundary. Their order is newest first.
-- Keep room in the Windows command line for paths and the remaining options.
local function input_order(latest)
  local ids = {}
  for id in pairs(latest) do
    if id:match("^[%w:._%-]+$") then ids[#ids+1] = id end
  end
  table.sort(ids, function(a, b) return latest[a] > latest[b] end)
  local bytes, count = 0, 0
  for _, id in ipairs(ids) do
    bytes = bytes + #id + 1
    if bytes > 12288 then break end
    count = count + 1
  end
  return table.concat(ids, ",", 1, count)
end

return function(opts)
  assert(opts.sort == nil or opts.sort == "relevance" or opts.sort == "lines" or
         opts.sort == "recent" or opts.sort == "oldest",
         "grep.sort must be relevance, lines, recent or oldest")
  assert(opts.order == nil or opts.order == "best" or opts.order == "newest" or opts.order == "oldest",
         "grep.order must be best, newest or oldest")
  rex.action{
    name = "bront_grep", title = "Bront · Search all panes",
    keywords = "scrollback grep conversations search",
    run = function(ctx)
      local sid = assert(ctx.session_id, "Select a session first")
      local bid = assert(ctx.block_id, "Select a terminal first")
      local r = assert(rex.call("target.resolve", {
        kinds = {"block"}, queries = {bid}, scope = {session = sid},
      }))
      local target = assert(r.results[1].target, "Source pane closed")
      local command = require("bront.command")(opts, "grep", "--pick", "--dismiss-on-blur", "--origin-session", sid)
      if opts.sort then table.insert(command, "--sort=" .. opts.sort) end
      if opts.order then table.insert(command, "--order=" .. opts.order) end
      if ctx.client_id then
        table.insert(command, "--client")
        table.insert(command, ctx.client_id)
      end
      if opts.provider then
        table.insert(command, "--provider")
        table.insert(command, opts.provider)
      end
      local input = input_order(opts.latest or {})
      if input ~= "" then table.insert(command, "--input-order=" .. input) end
      return assert(rex.session.new_layer{
        session_id = sid, window_id = assert(target.window_id), focus = true,
        bounds = {0.08, 0.06, 0.84, 0.88},
        layout = rex.layout.block{
          flavor = "com.superlogical.terminal.shell", label = "Bront search",
          -- A click during initial capture can end the picker immediately.
          -- Even that short-lived terminal must leave no empty overlay.
          options = {shell = "none", command = command,
                     exit = {on_completion = true, quick_exit_threshold_ms = 0}},
        }
      })
    end
  }
  if opts.key then rex.bind(opts.key, "bront_grep") end
end
