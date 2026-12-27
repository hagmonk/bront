local setup = dofile("lua/bront/cleanup.lua")
local run, answer, destroyed, state
local function reset()
  destroyed = {}
  state = {
    a = {}, b = {}, c = {},
    detached = {blocks={{placement="detached"}}},
    tab = {windows={{window_id="w"}}},
    unknown = {fail=true}, incomplete = {malformed=true},
  }
end
rex = {
  action=function(action)
    assert(action.name=="bront_close_empty")
    run=action.run
  end,
  ui={pick=function(opts) return answer(opts) end},
  call=function(method, args)
    if method=="session.list" then
      local sessions={}
      for id in pairs(state) do sessions[#sessions+1]={session_id=id} end
      return {sessions=sessions}
    end
    local id=args.session_id
    local s=state[id]
    if not s then return nil,"Gone" end
    if method=="session.view" then
      return {session_id=id,label=s.label or "Same name",revision=s.revision or 0,windows=s.windows}
    end
    if method=="session.list_blocks" then
      if s.fail then return nil,"Unavailable" end
      if s.malformed then return {} end
      return {blocks=s.blocks or {}}
    end
    assert(method=="session.destroy")
    assert(not s.blocks and not s.windows and not s.fail)
    destroyed[#destroyed+1]=id
    if s.rejected then return nil,"Rejected" end
    state[id]=nil
    return {}
  end,
}
setup{}
reset()
local preview=run({}, {preview=true})
assert(preview.count==3 and preview.skipped==2 and #destroyed==0)
for _,why in ipairs({"cancelled","timeout","none"}) do
  answer=function(opts)
    assert(opts.multiple and #opts.items==3 and opts.confirm=="Close selected")
    for _,item in ipairs(opts.items) do assert(item.selected) end
    if why=="none" then return {} end
    return nil,why
  end
  run({})
  assert(#destroyed==0)
end
answer=function() return {"b","b","unlisted","tab","detached"} end
assert(run({}).closed==1 and #destroyed==1 and destroyed[1]=="b" and state.a and state.c)
for _,change in ipairs({
  function() state.a=nil end,
  function() state.a.revision=1 end,
  function() state.a.label="renamed" end,
  function() state.a.blocks={{placement="detached"}} end,
  function() state.a.windows={{window_id="new"}} end,
  function() state.a.fail=true end,
}) do
  reset()
  state.c.rejected=true
  answer=function(opts)
    if opts.multiple then
      change()
      state.new={}
      return {"a","b","c","new"}
    end
    assert(#opts.items==2 and opts.items[1].id=="a" and opts.items[2].id=="c")
    return nil,"cancelled"
  end
  local report=run({})
  assert(report.closed==1 and #destroyed==2 and destroyed[1]=="b" and destroyed[2]=="c")
  assert(state.new and state.c)
end
state={}
answer=function(opts) assert(opts.title=="No empty sessions");return "ok" end
assert(run({}).closed==0)
print("cleanup tests passed")
