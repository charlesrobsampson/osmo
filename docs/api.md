# Using osmo as a library

osmo's document model is a Go package other programs can import:

| Import path | What it is |
|---|---|
| `github.com/charlesrobsampson/osmo/doc` | Documents from plain text, Markdown, JSON and EPUB books: words, sentences, paragraphs, headings with levels and parents, and table, code, image and diagram blocks. Reading from bytes, a reader or a file, and telling what a file is. |
| `github.com/charlesrobsampson/osmo/edit` | Hand a draft to the person's own editor and get the text back (see `edit` below). `edit/tea` is the Bubble Tea v2 wrapper. |
| `github.com/charlesrobsampson/osmo/reader` | The reader as a Bubble Tea v2 component for a host's pane (see the embedding contract below). The list of its exported names is `reader/testdata/api.golden`. |
| `github.com/charlesrobsampson/osmo/conversation` | A conversation with an agent as a Bubble Tea v2 component for a host's pane (see "A conversation in a host"). The list of its exported names is `conversation/testdata/api.golden`. |
| `github.com/charlesrobsampson/osmo/doc/convo` | Agent conversations (text with turn markers, or JSON lines) as a document whose turns are level-1 sections; `Follower` for a conversation still being written. The format is in [conversation-format.md](conversation-format.md). |

```go
d, err := doc.Load("plan.md")
if err != nil {
	return err
}
for i, h := range d.Headings() {
	fmt.Println(i, h.Level, h.Title, "parent", h.Parent)
}
```

## What is public and stable

Public means the packages above, and only the exported names in them. The list of
those names is `doc/testdata/api.golden`; a test fails when it changes, so a change
to the surface is always a reviewed change to that file.

- `doc.Document` is read-only. It has no exported fields; reads go through
  `WordCount`, `Word`, `WordText`, `Sentence`, `Paragraph`, `Heading`, `Block`,
  their counts, `SentenceOf`, `ParagraphOf`, and the walks `Words`, `Sentences`,
  `Paragraphs`, `Headings`, `Blocks`. A document never changes after it is
  returned, so it may be read from several goroutines.
- `doc.Word`, `Span`, `Heading` and `Block` are plain values. Changing a copy changes
  nothing. They may gain fields, so build them with field names.
- `Word.Code` is true when some of the word's text came from an inline Markdown code
  span: `` `go test` `` gives two words, both with `Code` set, and `` `go`, `` is one
  word, set. It is false for plain text and JSON, and for fenced and indented code,
  which are `Block`s with no words. A span in a conversation turn counts, because turns
  are read as Markdown. EPUB books do not set it yet. The flag never changes how a text
  splits into words or sentences. How to show such a word is the host's choice; the
  osmo program does not draw it differently yet.
- A heading's `Parent` is the index of an earlier heading with a lower level, or -1.
- `doc.ParseJSON` reads JSON and JSONC (comments, trailing commas, a byte order mark)
  as a section tree: keys are headings, array items are `[n]` headings, comments
  are text in their place. Input that is not JSON gives a `*JSONError` with the line
  of the first error. `Read` and `Load` take `FormatJSON` for `.json` and `.jsonc`
  and fall back to text, with `Document.Note` saying so (`Note` is a remark a host
  can show once; it is empty otherwise). `FormatAuto` is JSON when the input starts
  with `{` or `[` and parses, else text; `Load` uses it for a file with no extension that is at most `SniffBytes`, the same
  limit `Detect` has; `Read` itself has no such limit.
- `doc.ParseEPUB(r, size, limits)` reads an EPUB book from an `io.ReaderAt` as a
  section tree with the standard library alone (`archive/zip`, `encoding/xml`):
  chapters in spine order, titled and nested by the table of contents, a
  chapter's own headings below its entry, tables, code and pictures as blocks.
  `Document.Title` and `Author` hold the metadata (empty for other formats).
  `EPUBLimits` caps what the archive may unpack to and how many files it holds
  (zero fields mean 256 MiB and 20,000). A book over a limit matches `ErrTooLarge`,
  one with an entry name that would leave its folder or that is not a zip matches
  `ErrUnsupported`, and one with encrypted content (not just obfuscated fonts)
  matches `ErrProtected`. Parts that cannot be read are skipped and counted in
  `Note`. Nothing is written to disk. A picture block's source is
  `doc.EPUBImageSource` and the path in the book; `ExtractEPUBImage` copies one
  such picture to a writer you give, over a size cap, so the host decides where it
  goes (a name in the book is never a file name). `FormatEPUB`, `Read` and `Load`
  read books, `Load` also for a file that starts like one, and `Detect` says `Book`.
  A host shows pictures of a book by setting `reader.Options.ImageResolver`.
- `doc.Read`, `Load`, `Open`, `ParseText`, `ParseMarkdown`, `FormatOf`, `Detect`,
  `UnsupportedKind`, `LooksLikeText` and the limits `MaxSize` and `SniffBytes`.
  Errors match `ErrUnsupported`, `ErrTooLarge`, `ErrNoInput` and `ErrProtected` with `errors.Is`;
  their wording is for people and is not part of the contract.
- `doc.Builder` joins documents section by section (`Section`, `Clone`, `Build`).
  It is the only mutable public type and is surface to keep stable: `convo` uses it,
  and so can a host that assembles its own sections. It is not safe for concurrent
  use.
- `doc.Growing` is a document that gains words while it is read, for a host that shows
  a turn as it is written. `Append` adds words to the last section (the append path is on `Growing`,
  not on `Document`), `Section` starts a new level-1 section
  and `Close` ends the turn; `Snapshot` returns an ordinary `Document`. A `Document` still
  never changes, so it stays lock-free: a reader works on a snapshot and takes a later one
  when words come. `Growing` is safe for one writer and any number of readers.
  `Document.Open` is true for the snapshot of a growing document that is not closed, and
  false for every other document. Until `Close`, a word counts only when white space
  follows it, and the last sentence and paragraph may still be extended; after `Close` the
  last snapshot is what `ParseText` makes of all the text, however it was cut into chunks.
- `convo.Parse`, `Follower`, `Format`, `Turn`, `Problem`, `Result` (read through
  `Doc`, `Turns`, `TurnCount`, `Problems`, `Skipped`, `Adapter`) and `MaxInput`.
- Time: `Turn.Time` is when the turn was said, zero when unknown: from `timestamp` in a
  JSON line, `time=` or `date=` in a marker, or an adapter's `Record.Time` (Claude Code's
  `timestamp`); the first record of a turn gives it. `Follower.Receive(now)` gives the turns
  that arrive after the call, and say nothing themselves, the time `now()` returned;
  `Parse` and the turns read before `Receive` never get an invented time. `Reset` forgets
  `Receive`.
- Speakers: `Turn.Speaker` is who spoke, in every mode (the name from the conversation,
  else `Options.Names[role]`, else an adapter's `Record.Name`, else the role).
  `Options.Speaker` is `SpeakerOff` (the zero value: nothing is added to the words),
  `SpeakerWords` (the turn opens with the words `from: <name>`) or `SpeakerLabel` (the
  host shows the name apart from the words). A marker takes `name=value` and a JSON
  line a `name` field.
- Agent transcripts: `convo.Adapter`, `Record`, `Part`, `PartKind`, `Show`, `Options`,
  `ParseWith`, `NewFollowerWith`, `Follower.SetShow`, `ClaudeCode`, `Mapping` and
  `NewMapping`, with `ErrSkip`, `ErrUnknownAdapter` and `RecordError`. There is no list
  of adapters in the package: a host passes the ones it wants. `doc.Builder` gained
  `Subsection`, which nests a section under the latest one.

`doc` and `doc/convo` import only the standard library and goldmark. They never write
to the terminal, read the environment or the home directory, or start goroutines;
tests check the imports and the calls. `edit` has its own rules, below.

## Embedding contract: `reader`

`reader.New(doc, opts)` (and `FromString`, `FromPath`) make a `reader.Model` for a host
program to keep in a field and put in a pane. Its `Update` returns a `reader.Model`, not a
`tea.Model`: the host keeps the one it returns. `examples/host` is a small host.

```go
r, err := reader.FromPath("plan.md", reader.Options{ID: "plan", Store: reader.DirStore(dir), Color: true})
r.SetSize(w, h)
r.Focus()
// host Init:   return r.Init()
// host Update: r, cmd = r.Update(msg)   // forward every message, then handle the ones below
// host View:   r.View().Content in the pane; r.Needs() for the terminal settings
```

- **The component never ends the program.** `q`, `:q`, `:x` and `:q!` send `DoneMsg{ID, Reason,
  Pos}` instead of `tea.Quit`; the host decides what it means (close the pane, go back to a
  list, quit). `Reason` is `Quit` (the place was saved) or `QuitWithoutSaving`. `:wq` needs a
  config file to write and the component has none, so it answers that it cannot.
- **The host owns the terminal.** The component never asks for the alternate screen and
  never writes to standard output. `View` returns a `tea.View` with the reader's text in
  `Content`, plus `MouseMode` and `KeyboardEnhancements` when `Options.Mouse` and
  `Options.KeyRelease` are set; `Needs()` says the same as a value, for a host that builds
  its own `tea.View`. Mouse messages must come with positions relative to the pane.
- **Size.** The pane's size is `SetSize(w, h)`. A `tea.WindowSizeMsg` is ignored, because it
  is the host's whole screen. `Render` returns exactly `h` lines, none wider than `w` cells.
- **Focus.** A new reader has no focus. Without it, key, key release, mouse and paste
  messages are dropped, so the reader does not take the host's keys; timers and the answers
  to its own commands still count. `Focus()` gives the keys, and `Blur()` takes them, pauses
  the reader and returns a command that reports the position.
- **Messages.** All carry `Options.ID`, so a host with several readers can tell them apart.
  `PositionMsg{Pos, WPM}` is sent when the reader pauses at a new place, always on `Blur`, saves on its timer
  (`SaveEvery`, 30 seconds) if it moved, and is done; not for every word, `Pos()` reads the
  position at any time. `HeadingMsg` is sent when the reader moves into another section, and
  `Heading()` is the section now (`Index`, `Level`, `Title`, `Parent`, which are indexes into
  the document's headings, so a host can walk up for a breadcrumb). Before the first heading
  it is `Index -1` and `Heading()` returns false.
- **Restore and start.** The position comes from `Store` under `Options.Key` (`FromPath` uses
  the absolute path when there is none; a document that is not a file needs a key to be
  kept). `StartPos`, `StartTitle` or `StartHeading` (at most one) win over the saved place.
  `Seek(pos)` moves a running reader and reports a changed section, but not the position. `Store` is an interface with `Load` and `Save`; a
  failed `Save` is tried again and never stops the reader. `DirStore(dir)` keeps files in
  a directory the host chooses, and also keeps the marks.
- **Injected, or off.** `Clock` (a fake one in the host's tests), `Store` (nil keeps
  nothing), `Clipboard` (nil asks the program to write it with `tea.SetClipboard`, so the
  host's output does the writing; the host sees it as a command, not a write) and `Viewer`
  for images the terminal cannot draw (nil shows the alt text).
- **Keys and colors.** `Options.Keys` replaces the keys of an action by name over the
  `KeyPreset` (home when empty); an empty list unbinds it; `New` returns an error for an
  unknown action or key, or a clash. Each reader has its own keymap, so one reader's override
  changes no other. `Color` off is plain text; `Theme` is 256-color numbers, no styling
  library type appears in the package's types.
- **Two readers in one program share nothing.** Bubble Tea hands a command's message to the
  host, which forwards it to every reader; each reader's own messages are stamped and a reader
  ignores another's.
- **Not in the component yet:** following a conversation and replying, the file explorer,
  capital marks across documents, `:set` and saving layouts (the command line answers that
  they are not available here).

## A conversation in a host

`conversation.New(Options)` makes the conversation `osmo converse` and `osmo agent` show, as a
component with the same contract as `reader.Model`: the host owns the program and the
terminal, gives the pane its size with `SetSize` before the first `View`, calls `Focus` and
`Blur` as the keys move, forwards every message to `Update` and keeps the `Model` it returns.
`examples/conversation` is a small host.

- **The other side** is `Options.Adapter`. `conversation.Agent` talks to a stream-json agent
  such as claude, `Lines` to a program that reads and writes lines, and `File` follows a file
  another program writes. All three take a `Start` or `Run` the host passes in, so the host
  decides how a child is started; the component starts no process and reads no environment.
  The host owns the teardown of what its `Start` runs: `Process.Close` must end the child and
  everything the child started (a process group on Unix, killed after a grace period), and
  must wait for it, because `Close` of the component calls it and nothing else will.
  A host can also write its own `Adapter`. The component owns the adapter from `New` on and
  closes it in `Close`, which the host must call when it drops the component (it is safe to
  call twice).
- **Seed** is sent to the agent once, when the host runs `Init`, as if the person had typed
  it; the adapter shows it as the first turn. A seed that cannot be sent is said in the status
  row and the conversation goes on.
- **Done, never quit.** `q`, `:q`, `:x`, `:q!` and `ctrl+d` send `conversation.DoneMsg` (with
  `Options.ID`, the `Reason` and the position); nothing returns `tea.Quit`. `ctrl+d` is text
  while the person types a reply, a command or a search. The standalone `osmo converse` and
  `osmo agent` keep their own keys and do not end on `ctrl+d`.
- **Keys only while focused.** An unfocused component takes no key, mouse or paste, so the
  host's keys stay the host's. Timers and answers of its own commands always count.
- **Injected**: `Clipboard` (nil asks the program with `tea.SetClipboard`), `Edit` for the
  reply written with `a` (nil runs the person's own editor through the program), `Files` for
  `@` path completion in the reply typed with `I`, `Clock` (the polling of the conversation
  and the sending of replies; `Reader.Clock` times the playing), and `Log`, which hears sizes,
  counts and durations, never text. `Store` and `Key` keep the speed and place the way `reader.Options` do, and a `Store` that also
  implements `LabelStore` (`Record(Label) error`) turns the label keys on, with `AssumeRightAfter`
  for assumed labels; a label never carries the turn's words. With no `Store` nothing is kept and
  the label keys say so. The place only shows when the conversation is whole at the start, which
  a growing one is not, so in practice the speed is what comes back.
- **Look**: `Options.Reader` is a `reader.Options` for colors, theme, key preset and keys,
  mode (page when empty) and mouse; its ID, Store, Key and Clipboard are ignored. The inner
  reader's `reader.PositionMsg` and `reader.HeadingMsg` also come to the host, which can ignore
  them.

## Growing documents in a reader

`reader.NewGrowing(opts)` makes a reader over a document that starts empty and open. The host
feeds it with `Append(text)`, `Section(title)` and `Close()` (each returns a `tea.Cmd`, as `Seek`
does), or from a command with `AppendMsg{ID, Text}`, `SectionMsg{ID, Title}` and
`CloseMsg{ID}`, which a reader ignores unless the `ID` is its own. `examples/growing` is a
host that does it.

- The reader paces over the words that exist. At the last one it waits and shows a marker
  (`…`, or `...` without color) and goes on at the same pace when words arrive. It never
  runs ahead of what exists and never goes back. If words arrive faster than the pace it
  lags behind them and skips nothing; the go-to-end key (`G`) jumps to the last word that
  exists. Pivot, ticker, scroll and page all show the marker; a pane too short for it shows
  it in the status line. The status line of an open document shows the words so far in
  place of a percentage.
- `Close` ends the wait: the reader shows the last word and stops like any document. It sends
  no `DoneMsg` and never quits; the host decides what the end of a turn means.
- `Options.Log` (nil is silent) hears the word count, how many words the reader has not
  shown yet and whether the document is open, never any text.
- A reader that was not made by `NewGrowing` ignores `Append`, `Section` and `Close`.
- Each append takes a new snapshot and rebuilds the reader's timing tables, which is linear in
  the words so far (about 30 ms at 50,000 words, around a millisecond at a few thousand):
  give the reader a few words per message rather than one, for a very long turn.

## The user's own config and positions

A host that wants the person's own osmo settings and reading places asks for them; `New`
never reads the home directory or the environment, only these functions do.

```go
user, err := reader.UserOptions() // the file the osmo program reads
if err != nil {
	log.Print(err) // file:line: key: message, as osmo prints it
	user = reader.Options{}
}
opts := reader.Options{ID: "plan", Mode: "page", Store: reader.UserStore()}.Over(user)
r, err := reader.FromPath("plan.md", opts)
```

- `UserOptions()` reads `$XDG_CONFIG_HOME/osmo/config.json` (when the path is absolute), else
  `<home>/.config/osmo/config.json`, as JSONC. `OptionsFromEnv(getenv, home)` is the same with
  the environment given, for tests and for hosts with their own; `OptionsFromConfig(path)`
  reads one file. A missing file, or no home to look in, gives osmo's defaults. A file osmo
  cannot read gives the error osmo prints, naming the file, line and key; an unknown action or
  a clash in `keys` gives osmo's `config file: keys: ...`.
- What is taken from the file: `wpm`, `mode`, `preset` (the layout preset), `save_seconds`,
  the colours (as `Theme`), the key preset and the person's key overrides (`KeyPreset`,
  `Keys`), the pauses (`Pacing`: the comma, clause, sentence and paragraph multiples, long
  words, long sentences, parts and the block time) and what to do at each block (`Blocks`: `pause` or `skip`; page and scroll draw and stop at a
block, pivot and ticker show a placeholder for a beat and carry on, and `b` opens it).
  `color` is `always` on, `never` off, and `auto` on when `TERM` is set and not `dumb` and
  `NO_COLOR` is empty (`OptionsFromConfig` has no environment, so there `auto` is off and the
  host decides).
- Not taken: saved layouts and themes by name, the pane arrangement, `library`, `follow`,
  `reply`, `alt_screen`, `title` and the other settings the component does not have yet.
- `UserStore()` keeps positions where osmo does, in `$XDG_STATE_HOME/osmo` or
  `~/.local/state/osmo`, so a host and osmo share the place in a file. A position is keyed by
  the absolute path with symlinks resolved, so any spelling of the path finds it; `FromPath`
  already uses that path as the key. It is `nil` when there is no home, and a nil `Store`
  keeps nothing. For a document that is not a file, keep your own store (`DirStore` or your
  own `Store`) and your own `Key`. `UserStoreFrom(getenv, home)` is the same with the
  environment given.

### Precedence

User config first, then the host's `Options` fields that are set explicitly:
`host.Over(user)` returns `user` with every field `host` sets on top. Go cannot tell a field
left out from its zero value, so a field counts as set when it is not the zero value: a
non-empty string, a non-zero number or duration, a non-nil pointer, map, function or
interface, a `true` bool. Neither argument is changed.

| Field | The host's value wins when | Notes |
|---|---|---|
| `ID`, `Key`, `ImageDir`, `Mode`, `Preset`, `KeyPreset`, `WPM`, `SaveEvery` | not empty / not 0 | A saved speed for the document still beats `WPM`. |
| `Keys` | the action is listed | Per action. An empty list unbinds it. The person's overrides stay for the actions the host does not list, even when the host picks another `KeyPreset`. |
| `Theme`, `Pacing` | not nil | Replaced whole, not field by field, because 0 is a real value in both. |
| `Blocks` | the kind is listed | Per kind. |
| `Color`, `Plain` | `Color` is true, or `Plain` is true | A bool cannot say "off" from "not set", so `Plain` forces colour off and beats `Color` from either side, including the user's `always`. |
| `Store`, `Clock`, `Clipboard`, `Viewer`, `ImageResolver`, `OsmoProgramTune` | not nil | The config never sets them. |
| `Mouse`, `KeyRelease`, `Markdown` | true | The config never sets them. |
| `StartPos`, `StartTitle`, `StartHeading` | any is set | The host's three replace the user's three. |

`examples/host` does this: its own `ID` and store under `reader.UserOptions()`, with
`-own-store` to keep positions in its own folder instead of osmo's.

## What `cmd/osmo` uses

The `osmo` program is the first host of the component, so there is one code path for
reading. It reads documents with `doc` (and `doc/convo` for a followed conversation), runs
the reader as a `reader.Model` inside a small program model, and opens the editor for a
reply with `edit` and `edit/tea`. The program model forwards every message, gives the
component its size from `tea.WindowSizeMsg`, turns `reader.DoneMsg` into quitting, and
builds its `tea.View` from the component's, adding the alternate screen. It owns what the
component leaves to its host: the terminal, the state directory (through `reader.DirStore`),
the config file and the `:set` and `:w` behind it, the last and recent documents, and the
trips to the explorer and to another document.

It does not use the component for the file explorer, which is a separate screen built from
`internal/` packages, nor for the config commands (`osmo init`, `osmo config`, `osmo keys`,
`osmo colors`).

`osmo converse` and `osmo agent` run `conversation.Model` the same way, with the program's
own `OsmoProgramTune` (below) for what a host does not get.

### `Options.OsmoProgramTune`: for the osmo program, not stable, no compatibility promise

One field of `reader.Options` exists for the program and not for hosts. It is given the
reader's internal options and timing settings before the reader is built, to set what the
component does not offer: settings, following and replying, capital marks, the explorer and
document switches, the title, long-token and block modes, and the session kept across a
trip to the explorer. Its parameters are types in `internal/`, so no code outside this
module can use it. It is not part of the embedding contract above, it may change or go in
any release, and a host should leave it nil.

## Stability at v0.1.0

| | What | If it changes |
|---|---|---|
| Stable | The `Document` read methods and walks; the fields of `Word`, `Span`, `Heading` and `Block`; `Read`, `Load`, `Open`, `Parse*`, `Detect`, `FormatOf`; the errors that match with `errors.Is`; `Builder`; `Growing` and `Document.Open`; `convo.Parse`, `Follower`, speakers and `Turn`; `edit` and `edit/tea`; `reader.New`, `FromString`, `FromPath`, the `Model` methods (`Update`, `View`, `Render`, `SetSize`, `Focus`, `Blur`, `Focused`, `Pos`, `Seek`, `Heading`, `Needs`), `NewGrowing` with `Append`, `Section`, `Close`, `AppendMsg`, `SectionMsg` and `CloseMsg`, `Options.Log`, the messages with their `ID`, `DirStore`, `UserOptions`, `UserStore`, `Options.Over`, and the rules in the embedding contract (the component never ends the program, never takes the terminal, and `New` never reads the home directory). | A break raises the minor version and the golden file shows it. |
| Grows | The fields of `Word` and the other value types; the fields of `Options`, `Theme` and `Pacing`; the actions a `Keys` override can name and the presets. A new field is not a break; a host that builds these values by position or compares them whole is. | A line in the release notes. |
| May change | How text splits into words and sentences (store the text hash with a position); the wording of errors and of `Note`; the defaults of `EPUBLimits`; the shape of an agent transcript's records for an adapter other than `ClaudeCode`; what the keys do inside the reader. | Patch or minor release; no notice beyond the notes. |
| No promise | `Options.OsmoProgramTune`, and everything under "What is not public". | Any release. |

What the feedback on the first release settled (no entry open on 2026-11-28):

- O-L1: answered.
- c7: a word says it came from inline code (`Word.Code`).
- c13, c14: blocks work in every mode, and unknown inline HTML is text (T93).
- c16: a host reads the person's own config and positions on request (T94).
- The host owns the program's end (`DoneMsg`), the terminal and the files (T80, T81).

## What is not public

Everything else: every package under `internal/` (reader, explorer, config, state,
timing, keys, clipboard, layout, rendering), `cmd/osmo`, the command line, the config
file, key names, and the exact wording of messages. They can change in any release.

## Versions

osmo is v0 and the public packages follow the Go convention for v0: a release may
break the API. A breaking change to the public surface raises the minor version and
is called out in the notes of the change, and the golden file in the same change
shows exactly what moved. Patch releases only fix behaviour. Until a release is
tagged, pin a commit.

Parsing results (how a text splits into words and sentences) can improve between
releases; a host that stores word positions should store the text hash with them.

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
| `Editor` | Editor command line, which may carry arguments. Default `$VISUAL`, then `$EDITOR`, then `vi` (with `NoFallback`, no `vi`: `ErrNoEditor`). `Prepare` refuses, before writing the draft, an editor that is not set, not on `PATH` (`ErrNoEditor`), or a window editor such as `code` or `subl` without `--wait`/`-w` (`ErrEditorDetaches`). |
| `NoFallback` | An unset `$VISUAL` and `$EDITOR` is `ErrNoEditor` instead of `vi`. `Prepared.ExitCode` and `DoneMsg.Exit` give the editor's exit status. |
| `Title` | Name of the tmux pane or window. |
| `Getenv` | Where `VISUAL`, `EDITOR`, `TMUX` and `TMUX_PANE` come from. Default `os.Getenv`. |
| `Poll` | How often the file is checked for a save. Default 200ms. |
| `OnSave` | Called with the draft so far once a save has settled (the file unchanged for about two `Poll` intervals) while the editor is open. A save made just before the editor exits may only show in the `Result`. The same text twice in a row, and an empty draft, are not reported. |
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
