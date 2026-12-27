-- Only the helper needs the Rex path. Never pass it to a launched program.
return function(opts, ...)
  if opts.rex_cli then return {opts.binary, "--rex-cli", opts.rex_cli, ...} end
  return {opts.binary, ...}
end
