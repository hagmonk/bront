-- One snapshot of every terminal pane on the server: where it is, what runs in
-- its foreground, and its title. Run as `rex do - --json`; the return value is
-- printed as JSON. A pane whose method calls fail is still listed, with the
-- error, so the caller can tell "unknown" from "at a shell".
local T = "com.superlogical.terminal"

local function must(method, params)
  local r, err = rex.call(method, params)
  if err ~= nil then error(method .. ": " .. tostring(err), 0) end
  return r
end

local function block(method, session_id, block_id)
  local r, err = rex.block.call(T, method, { session_id = session_id, block_id = block_id })
  if err ~= nil then return nil, tostring(err) end
  return r, nil
end

-- Keep native commands, credentials, and environment inside the Rex process.
-- Only known agent/verb/id triples leave this script.
local verbs = { codex="resume", claude="--resume", agy="--conversation",
                pi="--session", hermes="--resume" }
local function native(sid, bid, process)
  local records, err = block("program_resume_records", sid, bid)
  if err or not records then return nil, nil, nil, "resume records unavailable" end
  local rejected
  for _, r in ipairs(records.records or {}) do
    if r.trusted and r.chosen then
      local cmd = r.command or {}
      local name = (cmd[1] or ""):gsub("\\","/"):match("([^/]+)$")
      name = (name or ""):lower():gsub("%.exe$", "")
      local fg = process and process.foreground
      if fg and r.owner and fg.pid == r.owner.pid and fg.name == r.owner.name and verbs[name] and
          cmd[2] == verbs[name] and cmd[3] and cmd[3]:match("^[%w][%w_%-]*$") then
        return true, name, cmd[3]
      end
      -- A custom or unrelated program still owns this pane.
      return true
    elseif not r.trusted then
      rejected = "Rex rejected a report"
    end
  end
  return nil, nil, nil, rejected
end

local principal = must("server.whoami").principal
assert((principal.kind == "peer" and principal.transport == "unix") or
       (principal.kind == "windows_peer" and principal.transport == "named_pipe"),
       "Bront recovery requires a local Rex socket or named pipe")
local status = must("server.status")
assert(status.host_id and status.host_id ~= "", "Rex host identity unavailable")
local send = rex.args and rex.args.dispatch
if send then assert(status.instance_id == send.instance_id, "Rex restarted before dispatch") end
local out = { instance_id = status.instance_id, panes = {} }
for _, s in ipairs(must("session.list").sessions) do
  local view = must("session.attach", { session_id = s.session_id }).view
  for _, w in ipairs(view.windows or {}) do
    for _, layer in ipairs(w.layers or {}) do
      for _, b in ipairs(layer.blocks or {}) do
        -- Rex can place remote terminals in local sessions. Never match
        -- a remote PID against local process or transcript metadata.
        if b.creator_name == T and not b.host and status.host_id == b.host_id and
            (not send or (s.session_id == send.session_id and b.block_id == send.block_id)) then
          local p, perr = block("process", s.session_id, b.block_id)
          local t, terr = block("title", s.session_id, b.block_id)
          local chosen, agent, id, reason = native(s.session_id, b.block_id, p)
          if send then
            local fg = p and p.foreground
            assert(not perr and not terr and not chosen and not reason and fg and
                   fg.pid == send.pid and fg.name == send.name and fg.cwd == send.cwd and
                   p.child and p.child.pid == send.child, "terminal ownership changed")
            return assert(rex.block.call(T, "write", {
              session_id = s.session_id, block_id = b.block_id, data = send.data,
            }))
          end
          table.insert(out.panes, {
            native = chosen, agent = agent, id = id, resume_error = reason,
            session_id = s.session_id,
            session = s.label,
            window_id = w.window_id,
            window = w.label,
            block_id = b.block_id,
            label = b.label,
            process = p,
            title = t,
            error = perr or terr,
          })
        end
      end
    end
  end
end
assert(not send, "local target unavailable")
return out
