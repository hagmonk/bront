-- One entry point. Importing the module registers no actions or bindings.
local function setup(config)
  config = config or {}
  local binary = config.binary or "bront"
  -- Share observed input only within this configuration generation.
  local latest = {}
  local function enable(name, default)
    local opts = config[name]
    if opts == nil then opts = default end
    if opts == false then return end
    if opts == true then opts = {} end
    assert(type(opts) == "table", name .. " must be a boolean or an options table")
    local values = { binary = binary, rex_cli = config.rex_cli }
    for k, v in pairs(opts) do values[k] = v end
    if name == "reorder" or name == "grep" then values.latest = latest end
    if name == "reorder" and not values.input_keys then values.input_keys = {"enter"} end
    require("bront." .. name)(values)
  end
  enable("grep", true)
  enable("launch", true)
  enable("navigation", true)
  enable("cleanup", true)
  enable("inspect", true)
  enable("reorder", false)
  enable("recover", false)
end

-- Keep manual setup independent of the installer. Preferences edits only a
-- generated, versioned stanza and never serializes arbitrary Lua callbacks.
local function managed(json)
  local entry = rex.json.decode(json)
  local p = entry.settings
  local function key(value) if value ~= "" then return value end end
  setup{
    binary = entry.binary, rex_cli = entry.rex,
    grep = p.search and {key=key(p.search_key), order=p.order, sort=p.sort},
    launch = p.launch and {split_key=key(p.split_key), tab_key=key(p.tab_key), yolo=p.yolo},
    navigation = p.navigation and {back_key=key(p.back_key), forward_key=key(p.forward_key)},
    reorder = p.reorder and {reorder_key=key(p.reorder_key), paused=p.reorder_paused,
                             config_path=entry.config},
    recover = p.audit,
    cleanup = p.cleanup,
    inspect = p.inspect,
  }
  rex.action{
    name = "bront_preferences", title = "Bront · Preferences…",
    keywords = "settings shortcuts configure",
    run = function(ctx)
      local target = assert(rex.call("target.resolve", {
        kinds={"block"}, queries={assert(ctx.block_id, "Select a pane first")},
        scope={session=ctx.session_id},
      })).results[1].target
      return assert(rex.session.new_layer{
        session_id=ctx.session_id, window_id=assert(target.window_id), focus=true,
        bounds={0.12,0.08,0.76,0.84},
        layout=rex.layout.block{
          flavor="com.superlogical.terminal.shell", label="Bront preferences",
          options={shell="none",command=require("bront.command")(
                     {binary=entry.binary, rex_cli=entry.rex}, "preferences", "--config", entry.config),
                   exit={on_completion=true}},
        },
      })
    end,
  }
end

return { setup = setup, managed = managed }
