return function(opts)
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
      local command = {opts.binary, "grep", "--pick", "--dismiss-on-blur", "--origin-session", sid}
      if ctx.client_id then
        table.insert(command, "--client")
        table.insert(command, ctx.client_id)
      end
      if opts.provider then
        table.insert(command, "--provider")
        table.insert(command, opts.provider)
      end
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
