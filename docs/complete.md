# Completion for your editor: `osmo complete`

```
osmo complete [--slash|--file] <prefix>
```

Prints what completes `prefix`, one candidate per line, plain text, no color. Nothing printed and exit code 0 means nothing matches (or, for `--slash`, that no `osmo agent` has run yet). Exit code 1 means the recorded session info cannot be read (run `osmo agent` again); exit code 2 means the arguments are wrong.

| | |
|---|---|
| `--slash` | the slash commands and skills the agent said it has, as `/name`. Commands that only work in the agent's own terminal screen are left out |
| `--file` | the files and folders of the current folder that start with `prefix`; a leading `@` is kept, folders end in `/`, hidden entries only for a prefix that starts with a dot, names with a space are left out (a mention would split at the space), at most 200 |
| neither | `--slash` when the prefix starts with `/`, else `--file` |

`osmo agent` records what the agent said in its `init` event (it comes with every turn) in `agent-session.json` in the state directory, replacing the last one when the agent's commands or skills change. The commands you are offered are those of the newest session that ran, wherever it ran. Nothing in the file is ever the text of a conversation.

## Vim and Neovim

The reply key `a` opens your editor on a draft named `.../osmo-edit-*/draft.md`. This completes `/command` at the start of a word and `@path` with Ctrl-X Ctrl-U:

```vim
function! OsmoComplete(findstart, base) abort
  if a:findstart
    return match(getline('.')[:col('.') - 2], '[/@][^ ]*$')
  endif
  let l:flag = a:base[0] ==# '/' ? '--slash' : '--file'
  return systemlist('osmo complete ' . l:flag . ' ' . shellescape(a:base))
endfunction

autocmd BufRead,BufNewFile */osmo-edit-*/draft.md setlocal completefunc=OsmoComplete
```

In Neovim's Lua configuration:

```lua
function _G.osmo_complete(findstart, base)
  if findstart == 1 then
    local before = vim.api.nvim_get_current_line():sub(1, vim.fn.col('.') - 1)
    return vim.fn.match(before, '[/@][^ ]*$')
  end
  local flag = base:sub(1, 1) == '/' and '--slash' or '--file'
  return vim.fn.systemlist({ 'osmo', 'complete', flag, base })
end

vim.api.nvim_create_autocmd({ 'BufRead', 'BufNewFile' }, {
  pattern = '*/osmo-edit-*/draft.md',
  callback = function() vim.bo.completefunc = 'v:lua.osmo_complete' end,
})
```

Inside the reader, `I` opens a one-line reply prompt where Tab does the same (see `agent.md`).
