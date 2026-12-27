-- Streams one JSON line per change that can alter what runs in a pane. Run as
-- `rex do --all -`; it exits when the server goes away. Only a normalized title change matters
-- as the Codex status spinner updates constantly.
local principal = assert(rex.call("server.whoami")).principal
assert((principal.kind == "peer" and principal.transport == "unix") or
       (principal.kind == "windows_peer" and principal.transport == "named_pipe"),
       "Bront recovery requires a local Rex socket or named pipe")
local titles = {}
local function emit(name)
  return function(ctx, _)
    if name == "block_closed" and ctx.block_id then titles[ctx.block_id] = nil end
    io.stdout:write(rex.json.encode({
      event = name,
      session_id = ctx.session_id,
      block_id = ctx.block_id,
    }) .. "\n")
    io.stdout:flush()
  end
end

for _, name in ipairs({
  "terminal.process_changed",
  "terminal.program_resume_changed",
  "terminal.child_exited",
  "block_created",
  "block_closed",
  "session_created",
  "session_destroyed",
}) do
  rex.on(name, emit(name))
end

rex.on("terminal.title_changed", function(ctx, event)
  local id = ctx.block_id
  if not id then return end
  local title = ((event or {}).title or ""):gsub("^[^%w]+", "")
  if titles[id] ~= title then
    titles[id] = title
    emit("title")(ctx)
  end
end)
emit("ready")({})
