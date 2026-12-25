local uv = vim.uv or vim.loop;
local dir = vim.g.hemux_dir;
local git = vim.fn.executable("git") == 1 and #vim.fn.finddir(".git", dir .. ";") + #vim.fn.findfile(".git", dir .. ";") > 0;
local list = git
  and "git diff --name-only -z --relative HEAD 2>/dev/null; git ls-files -zo --exclude-standard"
  or "find . -maxdepth 4 -type f -mmin -1 ! -path '*/.*' -print0 2>/dev/null";
local env = { GIT_OPTIONAL_LOCKS = "0" };
local last, busy, seen = nil, false, {};
local function newest(names)
  local file, at = nil, 0;
  for i = 1, math.min(#names, 2000) do
    local st = names[i] ~= "" and uv.fs_stat(dir .. "/" .. names[i]);
    if st and st.type == "file" and st.size < 2097152 then
      local m = st.mtime.sec + st.mtime.nsec / 1e9;
      if m > at then file, at = names[i], m end;
    end;
  end;
  return file, at;
end;
local function show(name)
  local path = dir .. "/" .. name;
  local old = seen[name];
  if not old then
    old = git and vim.fn.systemlist({ "git", "-C", dir, "show", "HEAD:./" .. name }) or {};
    if vim.v.shell_error ~= 0 then old = {} end;
  end;
  vim.cmd("silent! edit " .. vim.fn.fnameescape(path));
  local new = vim.api.nvim_buf_get_lines(0, 0, -1, false);
  seen[name] = new;
  local line = 1;
  while line < #new and new[line] == old[line] do line = line + 1 end;
  pcall(vim.api.nvim_win_set_cursor, 0, { line, 0 });
  vim.cmd("silent! normal! zz");
end;
local function check(names)
  local file, at = newest(names);
  if last == nil then last = at; return end;
  if not file or at <= last then return end;
  if vim.fn.mode() ~= "n" or vim.bo.modified or vim.fn.getcmdwintype() ~= "" then return end;
  last = at;
  show(file);
end;
local timer = uv.new_timer();
if timer then
  timer:start(0, 500, vim.schedule_wrap(function()
    if busy then return end;
    busy = true;
    local job = vim.fn.jobstart({ "sh", "-c", list }, {
      cwd = dir, env = env, stdout_buffered = true,
      on_stdout = function(_, data)
        pcall(check, vim.split(table.concat(data, "\n"), "\n"));
      end,
      on_exit = function() busy = false end,
    });
    if job <= 0 then busy = false end;
  end));
end;
