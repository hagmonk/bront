-- Read the foreground program on demand. Never put arguments in action results,
-- error messages, command invocations or the clipboard.
local function line(text)
  return (text:gsub("%c", function(c)
    return ({["\n"]="\\n", ["\r"]="\\r", ["\t"]="\\t"})[c] or string.format("\\x%02x", c:byte())
  end))
end

-- rex.exec.session uses a temporary terminal on the session host. Frame and
-- hex-encode its output so control sequences cannot run and missing scrollback
-- cannot silently turn a suffix into an apparent command.
local function command(pid)
  local platform = assert(rex.call("server.version", {})).platform
  local argv
  if platform:match("^windows_") then
    argv = {"powershell.exe", "-NoProfile", "-NonInteractive", "-Command", ([[
      $ErrorActionPreference = 'Stop'
      $c = (Get-CimInstance Win32_Process -Filter 'ProcessId=%d').CommandLine
      if (!$c) {exit 1}
      'BEGIN' + [BitConverter]::ToString([Text.Encoding]::UTF8.GetBytes($c)).Replace('-','') + 'END'
    ]]):format(pid)}
  elseif platform:match("^darwin_") or platform:match("^linux_") then
    argv = {"/bin/sh", "-c", [[
      c=$(/bin/ps -ww -p "$1" -o command=) || exit 1
      printf BEGIN
      printf '%s' "$c" | /usr/bin/od -An -tx1 -v || exit 1
      printf END
    ]], "bront", tostring(pid)}
  else
    error("Command arguments are unavailable on this platform")
  end
  local r = rex.exec.session(argv, {timeout=8, max_bytes=1048576})
  assert(r and r.ok, "Cannot read this process's arguments on the session host")
  local hex = r.output:gsub("%s", ""):match("^BEGIN(%x+)END$")
  assert(not r.truncated and hex and #hex % 2 == 0, "Incomplete command line. Nothing displayed.")
  return (hex:gsub("%x%x", function(b) return string.char(tonumber(b, 16)) end))
end

local function answer(value, why, detail)
  if value == nil and why ~= "cancelled" and why ~= "timeout" then
    error(detail or why or "Rex could not open the command palette")
  end
  return value
end

local function run(ctx)
  local scope = {session_id=ctx.session_id, block_id=assert(ctx.block_id, "Select a terminal pane first")}
  local function current()
    local result = rex.block.call("com.superlogical.terminal", "process", scope)
    assert(result, "Select a live terminal pane")
    if result.last_exit then error("The program has exited") end
    return assert(result.foreground, "Rex could not identify the foreground process")
  end
  local fg = current()
  local name = line(fg.name)
  local items = {
    {id="reveal", title="Reveal arguments…", subtitle="May show passwords or tokens"},
  }
  local function field(id, title, value)
    if value and value ~= "" then
      items[#items+1] = {id=id, title=title, subtitle=line(value)}
    end
  end
  field("script", "Script", fg.script)
  field("exe", "Executable", fg.invoked_path or fg.path or fg.name)
  field("cwd", "Working directory", fg.cwd)
  local choice = answer(rex.ui.pick{title=name .. " · PID " .. fg.pid, items=items})
  if not choice then return end
  local title, value
  if choice == "reveal" then
    local function check()
      local now = current()
      for _, k in ipairs({"pid","name","path","script","user_id","argv0"}) do
        assert(now[k] == fg[k], "Foreground process changed. Open Reveal running command again.")
      end
    end
    check()
    title, value = name, line(command(fg.pid))
    check()
  else
    for _, item in ipairs(items) do
      if item.id == choice then title, value = item.title, item.subtitle end
    end
  end
  -- Native selectable field, including long lines. Discard any edits.
  if value then answer(rex.ui.input{title=title, value=value, confirm="Done"}) end
end

return function(opts)
  rex.action{name="bront_inspect", title="Bront · Reveal running command…",
             keywords="process foreground arguments executable pid cwd inspect", run=run}
  if opts.key then rex.bind(opts.key, "bront_inspect") end
end
