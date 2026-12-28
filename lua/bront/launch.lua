-- Launch from the block that invoked the action, even if focus moves in the picker.
local helper = require("bront.command")
local terminal = "com.superlogical.terminal"
local agents = {
  { id = "pi", name = "Pi", fork = { "pi", "--fork" } },
  { id = "hermes", name = "Hermes", resume = "--resume", yolo = "--yolo" },
  { id = "agy", name = "Antigravity", resume = "--conversation", yolo = "--dangerously-skip-permissions" },
  { id = "claude", name = "Claude Code", fork = { "claude", "--fork-session", "--resume" },
    yolo = "--dangerously-skip-permissions" },
  { id = "codex", name = "Codex", fork = { "codex", "fork" },
    yolo = "--dangerously-bypass-approvals-and-sandbox" },
}
local known = {}
for _, agent in ipairs(agents) do known[agent.id] = agent end

local function recognize(proc)
  for _, field in ipairs({ "script", "invoked_path", "argv0", "name", "path" }) do
    local path = (proc[field] or ""):lower():gsub("\\", "/")
    local base = (path:match("[^/]+$") or ""):gsub("%.exe$", ""):gsub("%.cmd$", ""):gsub("%.js$", "")
    if known[base] then return base end
    if base == "hermes-tui" then return "hermes" end
    if path:match("/@anthropic%-ai/claude%-code/cli%.js$") then return "claude" end
    if path:match("/pi%-coding%-agent/dist/cli%.js$") then return "pi" end
  end
end

local function identify(opts, scope)
  local result = rex.exec(helper(opts, "identify", "--session", scope.session_id,
                            "--block", scope.block_id), { timeout = 5 })
  if result and result.ok then
    local decoded = rex.json.decode(result.stdout)
    if type(decoded) == "table" and known[decoded.agent] then return decoded end
  end
  return {reason="Conversation lookup failed"}
end

local function inspect(opts, scope)
  local found = identify(opts, scope)
  local process = assert(rex.block.call(terminal, "process", scope))
  local fg = process.foreground or {}
  local active, cwd = recognize(fg), fg.cwd
  local detected = active
  for _, ancestor in ipairs(process.ancestors or {}) do
    detected = detected or recognize(ancestor)
    cwd = cwd or ancestor.cwd
  end
  local agent = detected or found.agent
  return {
    agent = agent, id = agent == found.agent and not found.reason and found.id or nil,
    reason = found.reason,
    cwd = cwd or (agent == found.agent and found.cwd or nil), foreground = fg,
  }
end

local function uuid(s)
  if type(s) ~= "string" then return false end
  local a,b,c,d,e = s:match("^(%x+)%-(%x+)%-(%x+)%-(%x+)%-(%x+)$")
  return a and #a == 8 and #b == 4 and #c == 4 and #d == 4 and #e == 12
end

local function valid_id(agent, id)
  if agent.id == "hermes" then
    return type(id) == "string" and #id <= 256 and id:lower() ~= "latest" and id:match("^[%w][%w_%-]*$")
  end
  return uuid(id)
end

-- ACP forks return a persistent child. Only its ID may reach --resume.
local function branch(opts, agent, source)
  local result, err = rex.exec(helper(opts,
    "fork", "--agent", agent.id, "--parent", source.id, "--cwd", source.cwd
  ), {timeout=30})
  assert(result, err)
  assert(result.ok, result.stderr or "Could not fork conversation")
  local child = rex.json.decode(result.stdout)
  assert(type(child) == "table" and valid_id(agent, child.id) and
         child.id:lower() ~= source.id:lower(), "No independent fork returned")
  return child.id
end

local function answer(value, why, detail)
  if value or why == "cancelled" or why == "timeout" then return value end
  error(detail or why or "No picker available", 0)
end

-- Only built-in launches opt in. Never mutate shared fork templates or
-- pass a permission flag through to a shell, custom command or live pane.
local function agent_command(agent, yolo, id)
  local argv = { agent.id }
  if id then
    if agent.resume then
      argv[2] = agent.resume
    else
      for i, arg in ipairs(agent.fork) do argv[i] = arg end
    end
    argv[#argv+1] = id
  end
  if yolo == true and agent.yolo then
    -- Codex fork parses its own flags. Claude's --resume must precede the ID.
    table.insert(argv, id and agent.id == "codex" and 3 or 2, agent.yolo)
  end
  return argv
end

local function can_select_tab(ctx)
  if not ctx.client_id or not rex.client.inspect then return false end
  local ok, client = pcall(rex.client.inspect, {client_id=ctx.client_id})
  if not ok then return false end
  for _, action in ipairs(client and client.actions or {}) do
    if action.name == "session.select" then return true end
  end
  return false
end

local function create(scope, tab, label, cwd, command, initial_input, defer_focus)
  local layout = rex.layout.block{
    flavor = terminal .. ".shell", label = label,
    options = { cwd = cwd, command = command, initial_input = initial_input },
  }
  if tab then
    return assert(rex.session.new_window{
      session_id = scope.session_id, window_label = label, focus = not defer_focus, layout = layout,
    })
  end
  local size = assert(rex.block.call(terminal, "size", scope))
  local w, h = size.cell_width_px or 0, size.cell_height_px or 0
  if w == 0 or h == 0 then w, h = 1, 2 end
  return assert(rex.session.new_split{
    session_id = scope.session_id, anchor_id = scope.block_id, focus = true,
    direction = size.columns * w >= size.rows * h and "horizontal" or "vertical",
    side = "after", layout = layout,
  })
end

local function launch(opts, ctx, tab)
  local scope = { session_id = ctx.session_id, block_id = ctx.block_id }
  assert(scope.session_id and scope.block_id, "Select a terminal pane first")
  local source = inspect(opts, scope)
  local current = known[source.agent]
  local items, choices = {}, {}
  local function offer(id, title, label, command, subtitle)
    items[#items+1] = { id = id, title = title, subtitle = subtitle }
    choices[id] = { label = label, command = command }
  end
  if current then
    local can_fork = valid_id(current, source.id) and (current.fork or (source.cwd and source.cwd ~= ""))
    local subtitle = "Start a fresh conversation"
    if not can_fork then
      subtitle = "Fork unavailable · " .. (source.reason or "No verified conversation")
    end
    offer("same", "New " .. current.name, current.name, agent_command(current, opts.yolo), subtitle)
    if can_fork then
      offer("fork", "Fork this " .. current.name .. " conversation", current.name .. " fork")
    end
  end
  offer("shell", "Shell", "Shell")
  offer("run", "Run command…")
  for _, agent in ipairs(agents) do
    if agent ~= current then offer(agent.id, "New " .. agent.name, agent.name, agent_command(agent, opts.yolo)) end
  end
  for i, program in ipairs(opts.programs or {}) do
    if program.command then offer("custom_" .. i, program.title, program.title, program.command) end
    if program.fork and program.match and program.match(source) then
      offer("custom_fork_" .. i, "Fork " .. program.title, program.title .. " fork", function(now)
        assert(program.match(now), "The source changed. Open the picker again.")
        if type(program.fork) == "function" then return program.fork(now) end
        return program.fork
      end)
    end
  end

  local selected = answer(rex.ui.pick{
    title = tab and "Open in a new tab" or "Open in a split pane", items = items,
  })
  if not selected then return end
  local choice = assert(choices[selected], "Unknown program")
  local command = choice.command
  local child, initial_input
  if selected == "run" then
    local text = answer(rex.ui.input{
      title = tab and "Run in a new tab" or "Run in a split pane",
      placeholder = "Shell command", confirm = "Run",
    })
    if not text or not text:find("%S") then return end
    assert(not text:find("%c"), "Enter a single command line without control characters")
    -- Let the new interactive shell parse the line and stay open for output.
    -- Rex applies this only to the new block, even if the user moves focus.
    initial_input = text .. "\r"
  elseif selected == "fork" or type(command) == "function" then
    local now = inspect(opts, scope)
    assert(source.foreground.pid and now.foreground.pid == source.foreground.pid and
           now.agent == source.agent and now.id == source.id and now.cwd == source.cwd,
           "The source changed. Open the picker again.")
    if selected == "fork" then
      if current.resume then
        child = branch(opts, current, now)
        command = agent_command(current, opts.yolo, child)
      else
        command = agent_command(current, opts.yolo, now.id)
      end
    else
      command = command(now)
      if command == nil then return end
    end
  end
  if selected ~= "shell" and not initial_input then
    assert(type(command) == "table" and type(command[1]) == "string" and command[1] ~= "",
           "Provide a command as an argument list")
    for _, arg in ipairs(command) do assert(type(arg) == "string", "Invalid command argument") end
  end
  -- Let the invoking app activate the new tab once the picker action has
  -- returned. Activating here can make the queued selection a no-op.
  local defer_focus = tab and can_select_tab(ctx)
  local ok, created = pcall(create, scope, tab, choice.label, source.cwd, command, initial_input, defer_focus)
  if not ok then
    if child then error("Fork created. Resume " .. child .. " manually. " .. tostring(created), 0) end
    error(created, 0)
  end
  local block = assert(created.block_ids and created.block_ids[1], "Missing new pane ID")
  if not defer_focus then
    assert(rex.call("session.focus_block", {session_id=scope.session_id, block_id=block}))
  end
  if ctx.client_id then
    local window = created.window_id
    if not window then
      local result = assert(rex.call("target.resolve", {
        kinds={"block"}, queries={block}, scope={session=scope.session_id},
      }))
      local target = assert(result.results[1].target, "New pane closed")
      assert(target.block_id == block and target.session_id == scope.session_id, "New pane moved")
      window = assert(target.window_id, "Missing split window")
    end
    rex.client.queue("session.select", {session_id=scope.session_id, window_id=window})
  end
  return created
end

return function(opts)
  assert(opts.yolo == nil or type(opts.yolo) == "boolean", "launch.yolo must be a boolean")
  rex.action{ name = "bront_split", title = "Bront · Launch or fork in a split…",
              run = function(ctx) return launch(opts, ctx, false) end }
  rex.action{ name = "bront_tab", title = "Bront · Launch or fork in a tab…",
              run = function(ctx) return launch(opts, ctx, true) end }
  if opts.split_key then rex.bind(opts.split_key, "bront_split") end
  if opts.tab_key then rex.bind(opts.tab_key, "bront_tab") end
end
