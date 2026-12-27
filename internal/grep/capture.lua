-- Stream each pane independently from the local CLI.
local terminal = "com.superlogical.terminal"
local function emit(p)
  io.stdout:write(rex.json.encode(p), "\n")
end

local function capture(p)
  local function call(method, args)
    args = args or {}
    args.session_id, args.block_id = p.session_id, p.block_id
    local reply, err = rex.block.call(terminal, method, args)
    if not reply then error(method .. ": " .. tostring(err), 0) end
    return reply
  end
  p.title = call("title").title
  p.cwd = call("pwd").pwd
  local chunk = 512 * 1024
  local first = call("format", {format="text", trim=true, unwrap=true, max_bytes=chunk})
  local pieces = {assert(first.content)}
  local offset, total = #first.content, first.total
  if first.id then
    while true do
      local more = call("blob_read", {id=first.id, offset=offset, max_bytes=chunk})
      assert(more.id == first.id and #more.data > 0, "invalid scrollback chunk")
      pieces[#pieces+1] = more.data
      offset = offset + #more.data
      total = total or more.total
      if more.eof then break end
    end
  end
  assert(not total or total == offset, "incomplete scrollback")
  p.screen = table.concat(pieces)
end

local filter = rex.args.session
for _, s in ipairs(assert(rex.call("session.list")).sessions or {}) do
  if not filter or filter == s.session_id or filter == s.label then
    local res, err = rex.call("session.attach", {session_id=s.session_id})
    if not res then
      emit({session_id=s.session_id, error=tostring(err)})
    else
      for index, w in ipairs(res.view.windows or {}) do
        for _, layer in ipairs(w.layers or {}) do
          for _, b in ipairs(layer.blocks or {}) do
            if b.creator_name == terminal and b.block_id ~= rex.args.skip then
              local p = {session_id=s.session_id, session=s.label, window_id=w.window_id,
                tab=index, window=w.label, block_id=b.block_id, label=b.label}
              local ok, why = pcall(capture, p)
              if not ok then p.error = tostring(why) end
              emit(p)
            end
          end
        end
      end
    end
  end
end
