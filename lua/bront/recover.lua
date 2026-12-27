-- Recovery has a separate lifetime from the config. Reloading init.lua
-- never starts another daemon or sends commands to existing shells.
return function(opts)
  rex.action{
    name = "bront_audit", title = "Bront · Check recovery coverage",
    run = function(ctx)
      local result, err = rex.exec(require("bront.command")(opts, "recover", "audit"), {timeout = 30})
      assert(result, err)
      assert(result.ok, result.stderr)
      local items = {}
      for line in result.stdout:gmatch("[^\r\n]+") do
        local block, agent, status, reason = line:match("^([^\t]*)\t([^\t]*)\t([^\t]*)\t(.*)$")
        if block then
          table.insert(items, {id=block, title=agent .. " · " .. status, detail=reason, subtitle=block})
        end
      end
      if #items == 0 then items[1] = {id="none", title="No agent panes detected"} end
      rex.ui.pick{title="Recovery coverage", items=items}
    end
  }
  if opts.key then rex.bind(opts.key, "bront_audit") end
end
