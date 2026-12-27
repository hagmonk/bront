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
    local values = { binary = binary }
    for k, v in pairs(opts) do values[k] = v end
    if name == "reorder" or name == "grep" then values.latest = latest end
    if name == "reorder" and not values.input_keys then values.input_keys = {"enter"} end
    require("bront." .. name)(values)
  end
  enable("grep", true)
  enable("launch", true)
  enable("navigation", true)
  enable("reorder", false)
  enable("recover", false)
end

return { setup = setup }
