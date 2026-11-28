# Public Go API

osmo's reusable parts are public packages. Everything under `internal/` is not.

## `edit`

```go
import "github.com/charlesrobsampson/osmo/edit"
```

Hands a draft to the person's own editor and returns the text. It depends on the standard library only: no Bubble Tea, no osmo internals, no config and no home directory. It never ends the program and never writes to the terminal itself; the editor does.

```go
res, err := edit.Run(ctx, edit.Request{
    Text:    "Hi,\n",
    Context: "Reply to: can you review this?",
})
```

`Run` blocks until the editor closes.

### Request

| Field | Meaning |
|---|---|
| `Text` | The initial draft. |
| `Path` | Edit this file in place instead; it may not exist yet, and then the editor creates it (an editor that never saves it gives a cancelled result). `Text` and `Context` must then be empty (`ErrContextWithPath`); nothing is stripped from the file. |
| `Context` | Shown above the draft as comment lines, followed by a blank line, and removed from the result. Only those exact leading lines are removed, so a draft line that starts with the prefix is kept. |
| `Comment` | Comment prefix for the context. Default from `Ext`, else `# `. |
| `Ext` | Extension of the draft file, so the editor highlights it. Default `.md`. |
| `Placement` | `Beside` (default), `Below`, `Window` or `Replace`. Only inside tmux; `Replace` and everything outside tmux hand the terminal to the editor. |
| `Editor` | Editor command line, which may carry arguments. Default `$VISUAL`, then `$EDITOR`, then `vi`. |
| `Title` | Name of the tmux pane or window. |
| `Getenv` | Where `VISUAL`, `EDITOR`, `TMUX` and `TMUX_PANE` come from. Default `os.Getenv`. |
| `Poll` | How often the file is checked for a save. Default 200ms. |
| `OnSave` | Called with the draft so far on each save while the editor is open. |
| `Stdin`, `Stdout`, `Stderr` | What the editor gets when it takes the terminal. Default the process's own. |
| `Logger` | `log/slog` logger for sizes and durations. Never receives text. Default silent. |

### Result

- `Text`: the draft without the context lines.
- `Changed`: the text differs from what was offered (trailing newlines are ignored).
- `Cancelled`: the editor exited non-zero, or the text is empty or only whitespace. A cancelled result is not an error; `Text` still holds what was in the draft. When editing a `Path`, the file is left as the editor wrote it.

### How the editor is opened

- Inside tmux (`$TMUX` set, tmux 3.0 or newer, the server answers) the editor runs in a split made with `split-window` (or `new-window`), and `Run` waits on a tmux `wait-for` channel. Closing the pane under the editor cancels (the pane is watched, so this does not wait for the editor process to end). Cancelling `ctx` kills the pane.
- Otherwise the editor takes the terminal of the process. Cancelling `ctx` kills the editor.
- The draft lives in a private temporary directory, which is removed when `Run` returns.
- Saves are seen by polling the file's modification time and size, so two saves that leave both unchanged are seen as one.

### Prepare

`Prepare(Request) (*Prepared, error)` is the same session in steps, for hosts that run the editor themselves (`edit/tea` does). `Command()` is the editor as an `*exec.Cmd`, `Finish(err)` reads the draft back, `Split()` says whether `Run` would use tmux, `Run(ctx)` does all of it, and `Close()` removes the draft.

### Stable, and what breaks

Stable: the `Request` and `Result` fields above, `Run`, `Prepare` and its methods, `ParsePlacement`, the placement names, `ErrNoEditor` and `ErrContextWithPath`. New fields may be added; the golden test (`edit/testdata/api.golden`) shows every change to the surface.

What can break, and what you get:

- tmux older than 3.0: the editor takes the terminal; no `SavedMsg` from `edit/tea`.
- `$TMUX` set but the server does not answer (a stale variable): the same fallback to the terminal.
- No editor found: `Run` returns `ErrNoEditor` (wrapped with the name tried).
- `tmux` run from a shell that is not the person's own, or a pane that cannot start `sh`, is not supported.

## `edit/tea`

```go
import edittea "github.com/charlesrobsampson/osmo/edit/tea"
```

For Bubble Tea v2 programs.

```go
func (m model) Init() tea.Cmd { return edittea.Cmd(edit.Request{Text: "Hi,\n"}) }

func (m model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
    switch msg := msg.(type) {
    case edittea.SavedMsg: // msg.Result is the draft so far
    case edittea.DoneMsg:  // msg.Result, msg.Err
    }
    return m, nil
}
```

- `Cmd(Request) tea.Cmd` delivers one `DoneMsg{Result, Err}` when the editor closes.
- `SavedMsg{Result}` arrives for each save while the editor is open, in tmux only. Outside tmux the program is paused by `tea.ExecProcess` and sees only `DoneMsg`. Saves that arrive while the program is not reading (more than 16 queued) are dropped; `DoneMsg` still has the final text.
- `Cmd` takes no context: the editor closing is what ends it. `Request.OnSave` is replaced by the package.

Same stability and breakage notes as `edit`.

## `osmo edit`

`osmo edit [--context file] [--comment prefix] [--placement p] [file]`. With a file it edits in place and prints nothing. Without one it prints the new text to standard output; the exit code is 1 when cancelled and 2 for a usage error. When standard output is not a terminal the editor draws on standard error.
