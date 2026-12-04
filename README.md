# osmo

A terminal reader that shows text one word at a time in a fixed spot, at a speed you choose, so your eyes never have to track across lines.

`osmo file.md`, `pbpaste | osmo` and `osmo -c` open the reader, and bare `osmo` lists the files under the current directory. `osmo --follow` reads a growing conversation from a file or a pipe (see Follow mode), and `osmo converse` takes part in one.

## Install

```
go install github.com/charlesrobsampson/osmo/cmd/osmo@latest
```

This needs Go; it puts the `osmo` program in `$(go env GOPATH)/bin`.

## Plain text and Termux

Every feature works without color. With `NO_COLOR` set, a dumb or unset `TERM`, or `"color": "never"` in the config file, the screen keeps the same layout in plain text: the current word is wrapped in `[ ]` in ticker and page, set between dashes in scroll and left plain in pivot (see Read modes), frames are ASCII, and `osmo colors` prints numbers instead of swatches. The same holds in Termux. Mouse reporting is off on a plain terminal.

## Usage

```
osmo [flags] [path or folder]
osmo converse (--file path [--send command] | --lines command | [--resume path] -- command ...) [--speed]
osmo agent <cli> [session|latest] [--speed] [-- words for the cli]
osmo --follow <cli> [session|latest]

  -c           continue: resume the last document
  -L, --library  list the library folder from the config file instead of this directory
  --follow     keep reading as the input grows; a folder follows its newest .jsonl file
  --format name  how --follow reads: auto (default), text, jsonl, claude-code or a tool from the config
  --role name  the role of a reply made with the reply key (default: reply.role in the config, else user)
  --layout name  start in a preset or a layout saved with :w -l -n name
  --theme name   start with colors saved with :w -c -n name
  --long mode  show long tokens (paths, URLs, identifiers) as ticker (default), split or whole
  --no-config  ignore the config file
  --version    print the version and exit
  --help       show this help
```

Flags go before the path. A path cannot be combined with `-c`.

`osmo keys` lists the keys in use and any clash (see Changing keys).

## Edit

`osmo edit [--context file] [--comment prefix] [--placement p] [file]` opens your own editor (`$VISUAL`, then `$EDITOR`, then `vi`).

- With a file, the file is edited in place and nothing is printed.
- Without one, you write a new text; on success it is printed to standard output, and nothing is printed and the exit code is 1 when you cancel (the editor exits non-zero, or the text is left empty).
- `--context file` shows that text above the draft as comment lines (`--comment` sets the prefix, default `# `). The lines are removed from what is printed. It cannot be combined with a file.
- Inside tmux the editor opens in a split beside your pane (`--placement below`, `window` or `replace` to change that). Outside tmux, or with tmux older than 3.0, it takes the terminal.

The same is available to Go programs as the packages `edit` and `edit/tea` (see docs/api.md).

## Input

- `osmo path` reads a file.
- `pbpaste | osmo` (or `osmo < file`, or `osmo -`) reads standard input as plain text. A path on the command line wins over piped input. The keys are read from the controlling terminal, so the reader still works while the text comes through the pipe.
- `osmo folder` lists the files under that folder, as bare `osmo` does for the current directory. `osmo -L` (or `--library`) lists the folder named by `library` in the config file, wherever you are; it says so if there is none.
- `osmo` with no path, nothing piped and a terminal lists the files under the current directory (see Explorer). Without a terminal it does nothing.
- `osmo -c` continues the last file you opened, at its saved place and speed. It says so if there is none yet, or if that file is gone. Piped text has no name to remember it by, so it is never saved and `-c` never reopens it.

Agent conversations (turn markers or JSON lines) have a documented format in `docs/conversation-format.md`; `osmo --follow` opens them (see Follow mode), along with the session files of coding agents.

An unreadable path, a directory, or something that is not text (a NUL byte or invalid UTF-8 near the start, or a name ending in `.pdf`, `.docx`, an image or an archive) is refused with a message and exit status 1. Input over 64 MiB is refused.

`osmo file.md` shows the reader: the current word in the middle of the screen
with its pivot letter on a fixed column, and three rows at the bottom: the
current section title, then the speed, how far along you are and the time left, then
a message row that is blank until a message or the command line needs it, so nothing
above it moves. On a screen under six rows there is no room for it and a message
takes the place of the progress row. It starts paused. Files ending in `.md` or `.markdown` are read as Markdown,
`.json` and `.jsonc` as JSON (below), `.epub` as an EPUB book (below), any other file as plain text. The reader needs
a terminal.

Markdown's inline HTML keeps its usual handling (`<br>` is a space, `<kbd>`
and the other tags Markdown allows give their text, comments give nothing). A
tag CommonMark reads as raw HTML but that is not one of those, such as
`<request>` or `<id>`, is the writer's own text and is read as it is, angle
brackets included.

### EPUB books

`osmo book.epub` reads an EPUB book as a tree of chapters. The chapters come in
the book's reading order, titled and nested by its table of contents (`toc.ncx`,
else the `nav` document, else the headings in the chapters, else one section for
each file), so `w`, `e`, the tree and the section commands work as for Markdown.
A chapter's own headings nest below its entry, and a chapter the contents does
not list is read in its place, after the entry before it. Paragraphs, lists and
quotes are read as text; emphasis and other markup is dropped, and so is anything
in a `head`, `script`, `style` or `svg`. Tables, code and pictures are blocks as
in Markdown (see Blocks). A picture is unpacked only when you open it, into
`cache/epub` under the state directory, and is shown as its alt text when there
is no state directory. The title row shows the book's title; resume and marks
work as for any file. A part of the book that cannot be read (a missing file,
broken markup) is skipped, and the status row says how many until the first key.

A book is refused when it unpacks to more than 256 MiB or holds more than 20,000
files (a zip bomb), when an entry in it has a name that would leave its folder
(`../`), and when its content is encrypted (DRM). Nothing from the book is written
to disk under its own name. `docs/formats.md` lists what each format gives.

### JSON

A JSON or JSONC file is read as a tree that follows its keys. Each key is a heading,
nested by depth (so `w` and `e` and the section commands work), a scalar is read as
`name: osmo` under its key, and an array of scalars is one list. Keys deeper than
level 6 become level 6 headings titled with their path, `f › g › h`. An array of
objects gets a heading for each item, `[0]`, `[1]`, followed by the item's `name`,
`id` or `title` when it has one (`[1] bob`). Key order is the file's. Comments
(`//` and `/* */`) are read as text in their place: above a key they start its
section, at the end of a line they follow that line's value, at the top of the file
they come before the first heading. A comment at the end of an object or array is
read with that object, before its members. A trailing comma and a byte order mark are
fine. Text piped in, and a file with no extension, are read this way when they start
with `{` or `[` and are JSON. A `.json` file that is not valid JSON is read as plain
text, and the status row says `not valid JSON, reading as text (line 3)` until the
first key.

| Key | Does |
|---|---|
| space | play or pause |
| h, l | start of this sentence (or the previous one), start of the next |
| s, f | 25 words per minute slower, faster |
| q, ctrl+c | quit |

Each feature below lists its own keys. The default keys of every feature are
registered by the feature itself (`internal/keys`), and the keymap is built from
them.

## Hold

| Key | Does |
|---|---|
| j, k | hold to read forward or back; a tap steps one word |

Holding j or k pauses play and reads while the key is down. A terminal that
reports key release (kitty keyboard protocol) is used as such; on any other,
including Termux, the reader reads while key repeat keeps arriving and stops
when it ends. The keys come from the home keymap, a table in `internal/keys`.

## Jump

| Key | Does |
|---|---|
| gg, G | first word, last word |
| w, e | start of the previous heading, of the next heading (Markdown) |
| {n}% | word at n percent of the document, e.g. `50%` (digits, then %) |
| gu | the heading the current section sits under (its parent) |
| }, { | next, previous section at the same level in the same parent, skipping the sub-sections |
| g}, g{ | next, previous section at the parent's level: out of the current group, to the next one above |

A count repeats the step: `3}` goes three siblings on. At an end the key does
nothing and the status row says why (`no parent: this is a top section`, `no next section at this level`, `no previous section at the parent's level`, ...). Siblings share a parent and a level, so a section that skips a level (`#`, then `###`, then `##`) has the `##` as a sibling of no one. These
work from the reader, which they move, and from the tree while it has the keys,
where they move the selection from the section it is on and the reader stays
until you press enter.

## Marks and jump list

| Key | Does |
|---|---|
| m | set a mark: the next key, a letter or a digit, names it |
| , | jump to a mark: the next key names it |
| ,, | back along the jump trail |
| ,. | forward along the jump trail |
| M | list the marks and the jump trail |

Lowercase letters and digits are marks of the document, saved with its resume
position. Capital letters are global: `,A` in another document opens the
document where `mA` was set, at that position (the reader asks the program
running it to open it; a host that cannot shows a message and stays). Any other
key after `m` or `,` cancels. A "large jump" is `gg`, `G`, `w`, `e`, a percent,
a mark, and a search result, `n` or `N`. Each one records the word it left in
the trail, which keeps the last 100 and does not record a repeat of the
newest entry. `,,` steps back (and remembers where it started, so `,.` can
return); a new jump after stepping back discards the entries ahead, as a
browser does. Marks and trail are clamped when the document is shorter than
when they were saved.

`M` opens a list in the tree's column (the whole screen below 60 columns) with
two tabs, Marks and Trail. Tab switches, j and k (or up and down) choose, enter
goes there, esc or `M` closes. Rows are plain text: the key or percent, then
the words at that place; `>` is the selected row and `*` the current trail
entry. Everything works without color.

## Copy

| Key | Does |
|---|---|
| yw, yy, yp, ys | copy the word, sentence, paragraph or section being read |
| y (in peek) | copy what peek shows: the sentence it is on, the paragraph or the section |

The message row says what was copied ("copied: 41 words") until the next key,
or why it failed. Text is the words with single spaces, and a blank line
between paragraphs. A section copy carries its tables, code, images and
diagrams as raw Markdown, code and diagrams inside their fences. `ys` needs a
Markdown document with headings. Copying does not pause or move the reader.

## Tables and code

How a block shows depends on the read mode (r changes it).

- **Pivot and ticker** never show a block in pieces. In its place the reader
  shows a placeholder, `[table · 9 rows · b to view]`, `[code · go · 14 lines · b to view]`,
  `[diagram · b to view]` or `[image · b to view]` (`-` for `·` without color), for one
  word's time, and carries on. `b` or enter on it opens the block whole.
- **Page and scroll** draw the block inline, whole, where it is in the text.
  When the reading position reaches it playback pauses, as at the end of a
  section, and space carries on past it (enter passes it and stays paused).
  A block wider or longer than the pane shows what fits and a `… b to view`
  line; table cells are never wrapped there, a long one is cut with `…`.
  `b` opens it full screen.

An opened block fills the reader's area, scrolls (a table both ways), and esc goes back
to where reading was. With the tree focused enter belongs to the tree. A table
opens as a text grid: columns fit their widest cell (up to 24 cells; a longer cell
wraps onto more lines, so all of it shows), alignment follows the `:--`, `--:` and `:-:` of the delimiter row, and the
header stays on top. Code opens with line numbers and, for Go, Python, JavaScript and
TypeScript, shell, JSON, YAML, C and C++, Rust, Java and SQL, color for keywords,
strings, numbers and comments; other languages are shown uncolored. A long line wraps
the way neovim does with `wrap`, `linebreak` and `breakindent`: at spaces and after
punctuation, with the line's indent repeated, and mid-word only for a word wider than
the pane. The line number shows on the first row only, and what you copy is the
source, never the wrapped rows. In the reading panes a code block is still cut.
Set `blocks.<kind>` to `skip` to pass a kind without a placeholder, a
drawing or a pause.

| Key | Does |
|---|---|
| b | open the block the reader is at, full screen (`B` in the vim preset, where `b` is the previous heading) |
| j, k | scroll down or up a row (a wrapped row in code) |
| h, l | scroll a table left or right by a column; code wraps and does not scroll sideways |
| space | carry on reading after the block |
| enter | close the block and rest on the next word, paused |
| esc | close it and go back to where reading was |

Without color the grid is ASCII (`|`, `-`, `+`) and cut text ends in `~`.

## Read modes

| Key | Does |
|---|---|
| r | next read mode: pivot, ticker, scroll, page, and back to pivot |
| R | previous read mode: the reverse of `r`, so from pivot it goes to page |

- **pivot** is the default: one word with its pivot letter on a fixed column.
- **ticker** is one line: three words either side of the current word, which keeps the pivot column, so the eye does not move when you change mode. The guide mark pivot draws above the word stays above it (given three rows or more).
- **scroll** is the ticker turned vertical: one word per row, three words above and three below the current word, which stays on the same row as in pivot and every pivot letter on the pivot column. The current word is flanked by em dashes (`— word —`), in color and in plain text, and the others are not marked. The words move up as you read. On a short pane fewer words show, down to the current word alone; rows before the first or after the last word are blank. The text and sections are not shown, peek does that.
- **page** is the text wrapped into lines: the current paragraph's neighbourhood with the current line on the word row and the current word marked. The text moves up a line at a time as you read.

Tables, code and diagrams are drawn whole in page and scroll, between the text where they are, and the reader pauses when it reaches one; pivot and ticker show a placeholder instead (see Tables and code).

Both keys say the new mode on the message row until the next key. Changing mode never moves the reading position or stops play. With color the current word is highlighted; without color (a terminal without it, Termux) it is wrapped in `[ ]` in ticker and page, the same marker peek uses, and between dashes in scroll. Peek, when open, is drawn in place of any mode. The mode is not saved: each run starts in pivot.

## Long tokens

A token is long when it is wider than 14 cells, or has two or more separators
(`/` `_` `-` `.`) between letters: a path, a URL, `snake_case_name`, a long
identifier. A token with one separator that fits, such as `and/or`, `well-known`
or `e.g.`, is an ordinary word and is never split; neither are `3.14` and `1,000`,
where a digit sits beside the separator. A long token is cut after each separator,
and a piece that is still too wide is cut into even parts, never inside a wide
character or a character with its combining marks. The setting `long` says how the
pivot reader shows one: `--long ticker|split|whole` at the start, and `L` while reading.

| Key | Does |
|---|---|
| L | next way to show long tokens: ticker, split, whole, and back to ticker |
| < | moves the window back on a long token shown whole |
| > | moves the window on on a long token shown whole |

- **ticker** (the default) shows the whole token on one line with the part being read marked, and the pivot of that part on the pivot column, so the line slides under your eye as the parts step. Without color the part is wrapped in `[ ]`.
- **split** shows each part as a word of its own.
- **whole** is one flash of the whole token, as before. When it is wider than the reader, `<` and `>` move the window by half the width, so its end is always reachable; the window goes back to the pivot on the next word, and the line shows `…` where text is out of view.

Each part is shown for a word's time scaled by its width (6 cells is one word) and never less than half a word; the pause for a comma, a clause, a sentence or a paragraph comes after the last part. `whole` times a token as a single word. The time left counts every part. Parts apply to the pivot read mode only, and the reading position is still the word: marks, search, copy and resume work on whole tokens, and a resume starts at the first part. Hold-to-read steps by words.

## Pauses

A word is shown for a minute divided by `wpm`, times a pause multiplier. The largest that applies wins:

| After | Key | Default |
|---|---|---|
| a comma or a dash | `comma_mult` | 1.5 |
| a word ending in `;` or `:`, and a lone `·` (as in `### J53 · Session spend`) | `clause_mult` | 1.75 |
| the last word of a sentence | `sentence_mult` | 2 |
| the last word of a paragraph | `paragraph_mult` | 3 |

A clause is never paused less than a comma. `·` inside a word (`a·b`) and a time such as `12:30` do not pause. `clause_mult` 1 gives the comma pause on `;` and `:` and none on `·`.

A sentence of more than `long_sentence_words` words (default 40; 0 turns it off) is not left unbroken: after every 25 words with no pause the 25th word is shown a little longer, halfway between 1 and `clause_mult`. Any pause restarts the count. `clause_mult` 1 turns this off too.

Only the delays change, never the words or their order, and every read mode uses the same delays. The keys are in the config file, `osmo init`'s template, `:set` and `config check`.

## Peek

`d` pauses and replaces the word with its context, in the reader's own space.
The first level is the sentence being read; `d` again shows the paragraph, then
the section (from the nearest heading to the next; only with Markdown headings),
then the sentence again. The word being read stays on the row the reader draws
it on. In the sentence level its pivot letter stays on the same column too; in
the paragraph and section levels the text is wrapped, so only the row is fixed.
The word is shown in reverse video, or between `[` and `]` without color (the
brackets take the place of the spaces beside the word, so nothing shifts).

| Key | In peek |
|---|---|
| d | the next level |
| D, esc, space | close; the reader stays paused where it was |
| j, k | scroll a line down or up (paragraph and section), stopping at the first and last line |
| h, l | previous or next sentence: the sentence level shows it, the others scroll to it and stop at the edges of the paragraph or section |

Other keys still work: s and f change the speed, q quits, and keys that move the
reader (gg, G, w, e, a percent) make peek follow the new position. Peek draws
inside the reader's area, so an open tree or kept search results stay beside it.
`/` closes peek and opens the search prompt; while the prompt is open `d` is
text. With search results kept (after enter), `d` opens peek beside them, and
esc closes peek first, then the search.

## Search

| Key | Does |
|---|---|
| / | search: type a query |
| n, N | next, previous match of the last search |

Search (`/`) pauses the reader and opens a prompt on the message row. The query
is plain text, not a regular expression, and ignores case unless it has an
uppercase letter. It matches over the whole document, across sentence and
paragraph ends, so `sat. the` finds that run of words. Results show as snippets
in the tree's column (the whole screen below 60 columns) as you type, with the
reader staying where it is. While the prompt is open every key is text, except
enter, esc, backspace, ctrl+u, up/down (or ctrl+p, ctrl+n) to choose a result,
and ctrl+c to quit. Enter jumps to the chosen result and stays paused; n and N
then step through the matches, wrapping. Esc in the prompt, before enter,
returns to where you pressed `/`. After enter, esc and t both close the results
and keep the new place; `,,` goes back along the jump trail to where the search
started.

## Follow mode

`osmo --follow` reads a conversation (see `docs/conversation-format.md`) from a file or from a pipe and keeps reading as it grows. New turns are added without moving the reader, whether it is paused or flowing; the status row says `3 new turns` until the reader reaches the last turn.

| Key | Does |
|---|---|
| G | in follow mode, jump to the first word of the latest turn |
| ], [ | next, previous turn that needs a decision, wrapping round |
| gm | show or hide when each turn was said (`timestamps_toggle`; `gb` in the lefty preset) |
| a | reply to the turn the reader is in (or the tree's, while the tree has the keys), see Replying |
| I | type a short reply in the prompt, Tab completes `/` commands and `@` paths (with `osmo agent`) |
| P | cycle the agent's permission mode: default, acceptEdits, plan (with `osmo agent`) |
| O | change the agent's model: opens the prompt on `model ` (with `osmo agent`) |
| H | interrupt the agent (with `osmo agent`) |
| c, x | say that the `?` on the turn the reader is in (or the tree's) was right, or wrong, see Labelling guesses |

(`r`, which one might expect for reply, is the read mode, so the reply key is `a`, for answer. It can be rebound like any key: `"bind": { "reply": ["u"] }`.)

Each turn says who spoke. By default the first words of a turn are `from: claude` or `from: alex`, read at the normal speed and counted in the stats, so you hear the speaker before the words. The name is, in this order: a name the conversation gives (`name=claude` in a turn marker, a `name` field in a JSON line), else `follow.names` in the config (`"names": { "user": "alex", "agent": "claude" }`, role to display name), else, for Claude Code sessions, `claude` for the agent (from the model id), else the role as written (`commodore`). osmo never guesses the name of the person from the environment or the machine: it is what the config or the file says, or `user`. `follow.speaker` chooses how it is said: `words` (default), `label` (a fixed `from: name` line above the word in the reader pane, not read and not counted) or `off`; it is read when osmo starts. The role heading in the tree stays the role.

Each turn can show when it was said. The time is the turn's own (`timestamp` in a JSON line or a Claude Code record, `time=` or `date=` in a turn marker); a turn that says nothing and arrives while osmo is following is stamped with the time osmo received it; a turn already in the file when osmo starts, and plain text, has none and shows none. It is shown compact, `14:32`, in the tree after the marks, and with `follow.speaker` `label` in the reader pane beside the speaker (`from: claude (14:32)`); with `words` or `off` only the tree shows it. The date comes first when the turn is on another day than the one before it or than today (`Jan 2 14:32`, and the year too when it is not this one). In a narrow tree or pane the time is dropped before the title is cut, and it is plain text, so it shows without color. `follow.timestamps` is `on` (default) or `off`, and `gm` flips it while reading.

A turn needs a decision when its author says so (`decision` in a marker, `"needs_decision": true` in JSON lines): the tree marks it `!`. Turns that say nothing may be marked `?` when their text matches one of the `follow.patterns` of the config; the two marks have their own colors. What the author says always wins over a pattern. `follow.patterns` is a list of regular expressions in the config (a bad one is refused when the file loads, an empty list turns the guess off, turns by `user` are never guessed); `osmo init` shows the defaults.

#### Labelling guesses

A `?` is a guess, and you can say whether it was right: `c` when the turn did need a decision, `x` when it did not. The key acts on the turn the reader is in (or the tree's, while the tree has the keys), only on a turn marked `?`; on any other turn the status row says so and nothing is written. A second label on the same turn is a new line, and the later one is the one that counts. Both keys can be rebound (`label_right`, `label_wrong`).

Each label is one JSON line added to `labels.jsonl` in the state directory (`$XDG_STATE_HOME/osmo`, or `~/.local/state/osmo`), a file only you can read:

```json
{"v":1,"at":"2026-11-29T05:53:22Z","turn":1,"id":"a1","guess":"decision","label":"right","source":"manual","text":"It holds 2 GB. Shall I delete it?"}
```

`text` is the turn's own words (without the `from:` osmo adds). `labels.keep_text` (`on` by default, `off` leaves `text` out) says whether it is kept; the log never holds it. The file is created by the first label: running osmo, reading, following and quitting without giving one writes nothing. osmo never reads the file back: nothing is learned from it, the patterns and the guess do not change. A label that cannot be saved is said in the status row and never stops the reader.

`labels.assume_right_after` is off (`0`, the default). Give it a number of seconds and a `?` turn the reader has stayed in for that long without a label is recorded once as `"label":"right","source":"assumed","review":true`: you saw it and did not object. The time counts only while the reader is in the turn, and coming back resumes it. A label you give by hand is always written, and the assumed line is the one to ignore. An assumed label is a hint, not a fact: every such line says `"review":true`, and no code of osmo uses them. Anyone who wants to train or tune anything from this file must have a person review the assumed lines first. Both settings are read when osmo starts.

### Agent transcripts

`osmo --follow session.jsonl` reads the session files of command-line coding agents without a converter. `--format auto` (the default) asks each known tool whether the first line is its own, then tries conversation JSON lines, then plain text; `--format claude-code` (or the name of a tool from the config) forces one. Claude Code's files live under `~/.claude/projects/`.

`osmo --follow folder` follows the newest `.jsonl` file in the folder. When a new file appears there the reader switches to it, from its start, and the status row says `following name.jsonl`; a file that was already there never takes the reader back. A folder with no transcript is refused.

`follow.show` (`:set follow.show=text|tools|all`, also in the config) says how much is read: `text` (default) is what was said, `tools` adds each tool call and result as a section nested under the turn (`tool: Bash`, `result`), and `all` adds `thinking`. Changing it keeps the reader in the same turn. Text that the tool injected into user messages (system reminders and the like) is never shown, side-chain records are left out, and records of unknown kinds are skipped and counted, never fatal. A line that cannot be read is a problem with its line number, never with its text; the status row says how many lines were unreadable and where the first is, and how many records were skipped.

Another tool that writes JSON lines needs no code, only an entry in the config naming the field paths (dotted, nested objects only):

```json
"adapters": { "mytool": { "role": "who", "text": "message.body", "id": "n",
  "tool": "call.name", "user": ["human"], "agent": ["bot"] } }
```

`role` and `text` are required. `text` may be a string or a list of strings and `{"text": ...}` objects. A line where `tool` is a non-empty string is a tool call of that name, nested under the turn before it. `user` and `agent` list the role values that mean those roles; lines with any other role value are skipped (with neither given the role is used as written). With `--format auto` the tool is chosen when the first line has the role and text fields, so give such a tool its own name with `--format mytool` if its lines look like another format's.

### Replying

With `osmo --follow file`, `a` opens your editor (`$VISUAL`, then `$EDITOR`, never `vi`: with neither set, or with an editor that cannot run, the status row says so and what to set, and with an agent `I` replies in place; in tmux beside the reader, elsewhere over it) with the turn you are in quoted as comment lines. When the editor closes with text, the reply is added as a new turn at the end of the file, in the form the file is in (a turn marker or a JSON line), with the next id for the role, and it comes back through the follower like any other turn. A cancelled or empty reply writes nothing, and a failure to write only shows in the status row.

The role is `user`, or `--role name`, or `reply.role` in the config (`"reply": { "role": "charles" }`); the flag wins. The id is the first letter of the role and the next number not used in the file, so a thread file with `c1` to `c7` gets `c8` for `charles`. The file is only ever appended to, in one write of whole turns.

Replies are not possible where there is no file to add to: a pipe, a followed folder, or a coding agent's own session file (the status row says why before the editor opens). `docs/conversation-format.md` says how a reply is written.

A file that is cut short or replaced is read again from its start. A pipe that closes shows `ended` and the reader stays open. A followed input keeps no resume position. With `OSMO_LOG=info` set, counts and timings (never text) go to `osmo.log` in the state directory.

### Conversing

`osmo converse` is follow mode with the other side of the conversation attached, so you read what an agent says and answer it from the reader.

```
osmo converse --file thread.md --send 'jybe thread reply demo --as charles -'
osmo converse --lines ./my-agent --speed
osmo converse -- claude -p --input-format stream-json --output-format stream-json --verbose --include-partial-messages --permission-prompts host
```

- `--file path` follows a conversation file that another program writes, in the thread format (`docs/conversation-format.md`). `--send command` is run through `sh -c` for each reply, with the reply on its standard input. osmo never writes the file itself, so the program that does keeps the turn ids. osmo knows nothing about what the command is; for a jybe thread it is the `jybe thread reply` line above.
- `--lines command` talks to a program instead: every line it writes is part of its answer, and each reply is one line on its standard input (line breaks in a reply become spaces). The reader shows the exchange as turns of `agent` and `user`.
- `-- command ...` runs an agent that speaks Claude Code's stream-json and keeps it running for the whole conversation. Its text streams into the open `agent` turn; a tool use is a one-line `tool` turn with the full input behind `b` and its result folded under it; thinking shows with `follow.show = all`. When the agent asks for permission or asks a question, the turn says so and your reply is the answer (`y` or `n`, or the answer text); the agent waits until then. A reply while the agent answers waits its turn (`reply pending`); a reply that starts with `!` interrupts it and goes at once. `--resume path` shows an earlier conversation first. `docs/stream-json.md` has the details. With `osmo agent`, `I` types a short reply with Tab completion for `/` commands and `@` paths, and `P`, `O` and `H` change the permission mode and the model and interrupt (`docs/agent.md`); `osmo complete` gives your editor the same candidates (`docs/complete.md`).
- The reply key is the one of follow mode: `a` opens your editor with the turn you are in as context. A draft that is changed and not empty is sent; a cancelled or empty one sends nothing. Without `--send` the status row says there is nothing to send with.
- The status row says where the last reply stands: `reply pending` (sent, not in the conversation yet), `reply answering` (it is in the conversation, the answer is not) and `reply interrupted` (another reply went out before the answer, or the conversation ended first). The reply is the first turn after the send whose role differs from the turn you replied to, and the answer is the next turn by another role than the reply's, so this needs the two sides to have different roles; it goes away when the answer arrives. A send command that fails shows `reply not sent` and its error, and the reader goes on.
- `--speed` starts in pivot mode, one word at a time at your speed. Without it the conversation opens in page mode. Either way the usual keys change the mode and play and pause, and a conversation that is still growing makes the reader wait at its last word.

### Talking to an agent CLI

`osmo agent` is `converse` with the command line already known. A profile says how to run a CLI, how to resume a session and where its transcripts are; Claude Code is built in.

```
osmo agent claude                 a new session
osmo agent claude <sessionId>     continue a session of this folder's project
osmo agent claude latest          continue the newest one
osmo agent claude latest --speed -- --model haiku
osmo --follow claude latest       only read it: no child is started
```

The session's transcript is shown first, then the agent's answers; everything else works as in `converse`. Words after `--` go to the CLI, and `--speed` starts in pivot mode. Sessions are looked up under `~/.claude/projects` for the folder you start osmo in, so run it from the folder the session was made in; a missing session says which folder was searched. `claude -p --resume` and an interactive Claude session cannot both write one session: close the interactive one first (when a resumed agent ends, osmo says so next to the child's exit status and error). Other CLIs are added in the config under `agent.profiles`; `osmo config check` checks them. `docs/agent.md` has the fields.

## Tree

| Key | Does |
|---|---|
| t | open the tree with the keys; with the tree open, move the keys between the tree and the reader |
| o | close the tree, whoever has the keys |

The tree pane (60 columns or wider) lists the headings, or the first words of
each paragraph when there are none. A `*` marks the section being read and `>`
the selection, so it works without color. While it is open, j, k and the arrow
keys move the selection, enter jumps the reader there, and esc closes it. `t`
hands the keys back to the reader and leaves the tree open; press it again to
take them. `o` closes the tree whoever has the keys; `esc` closes it only while
the tree has them. The first row of the pane says which side has the keys:
`[Tree]` when the tree does and `[Reader]` when the reader does (also bold and
underlined when color is on).

### Folding sections

| Key | Does |
|---|---|
| za, zc, zo | toggle, collapse, expand the section |
| zR, zM | expand every section, collapse every section |
| - | in the tree: toggle the section under the selection (unless you bind `-` to something) |

A section with sub-sections shows `▸ title (N words)` when collapsed and `▾
title` when expanded (`+` and `-` without color), and its
sub-sections leave the tree, so a section with a hundred of them takes one row
and scrolling the tree passes over them. The keys act on the section under the
selection while the tree has the keys, and on the section being read when the
reader has them. Folding changes only the tree: the reader reads every word in
every mode, and the counts and percent do not change. A jump, a search or a
mark that lands inside a collapsed section from outside it opens the sections
above, so the `*` is on screen; reading on, or jumping, inside the section that
is already collapsed leaves it collapsed, and the `*` stays on its row; collapsing a section whose sub-section holds the selection moves the
selection to the section. The collapsed sections are saved with the position,
as marks are, by the position of the heading's first word: editing the document
above a collapsed section can move or lose its fold.

A heading wider than the pane is cut and ends in `…`. With `tree_numbers` set to
`relative` (`:set tree_numbers=relative`, saved by `:w -s`, or `"tree_numbers":
"relative"` in the config) each row shows how many entries it is from the
selection, and the selected row shows `0`, so `7j` then enter jumps to the entry
marked 7. The numbers cost a few columns of the pane; a heading that fit before
is still shown whole when the screen has room. `off` is the default.

## Mouse

| Mouse | Does |
|---|---|
| click a tree entry | jump there and pause, whoever has the keys |
| click the reader | play or pause, only with `OSMO_CLICK_PLAY=1` |
| wheel over the reader | one word back (up) or forward (down) |
| wheel over the tree | move the selection one entry |

Mouse reporting is on whenever the terminal is not plain (`TERM` unset or
`dumb`); `OSMO_MOUSE=0` turns it off. While it is on, the terminal passes
clicks and the wheel to osmo, so **hold Shift to select text** with the mouse.
Everything the mouse does has a key, and the mouse does nothing while the help,
search, marks or peek views are open.

## Presets and panes

| Key | Does |
|---|---|
| tab | the next preset: bare, quiet, guided, dash, cockpit, pop, then bare again |
| i | show or hide the stats pane |
| K | show or hide the keys pane; in `guided` and `cockpit` it holds a hint, `? for all keys` |
| ? | open the full help: every key, grouped, including the keys inside peek, the tree and search results. Scroll with `j`/`k`, the arrows or PgUp/PgDn; `?` or `esc` closes it |
| T | the next tab of the slot that holds tabs (the right column of `dash`) |

osmo starts on `quiet`. A preset says which panes are on screen:

| Preset | Shows |
|---|---|
| bare | the reader alone; the title row and the section and progress rows stay blank; the message row shows a message or a prompt when there is one |
| quiet | the reader and the section, progress and message rows |
| guided | quiet and the keys row under the reader (a hint to press `?`) |
| dash | quiet and a right column with the Stats and Keys tabs |
| cockpit | the tree on the left, the stats on the right and the keys row (the hint) under them |
| pop | cockpit's panes, blank while the text flows and filled when you pause |

Every other preset shows what is being read on the first row: the file name, or `stdin` for piped text (not on screens shorter than 6 rows). A name wider than the screen is cut at the start, so its end stays.

In `pop` the space of the panes is kept while the text flows, so the word never
moves when they appear. The tree, `i` and `K` work in any preset; `Tab` drops
what they changed. The side columns need 60 columns and the keys row 9 rows,
or they are left out. The stats pane shows the word number, the percent
(marked `~` while blocks are still ahead), the speed, the time left of the words
with the number of blocks after it (`3:00 + 2 blocks`), and a thin bar of how much
of the text is read. In Markdown with headings, after the first heading, it adds
the section number and title, the words read of the section, the time left in
the section and a bar for the section. The bars are plain `=` and `-`. The keys pane lists the bindings of the active keymap, grouped by
feature (`core:`, `jump:` and so on), with an action on two keys as one entry
(`q or ctrl+c quit`). It is built from the keymap each time it is drawn, so a
rebinding shows at once. A pane too short for every group, such as the keys
row, shows the first groups and cuts the rest. Both panes are plain text.

A tree that a preset shows leaves j and k to the reader; press `t` to give it
the keys, `t` again to hand them back, and `o` to close it.

On a terminal with no color (`TERM` unset or `dumb`, or `NO_COLOR` set) the
screen is plain text with the same layout, and the alternate screen is not
used. The pivot letter is then marked only by the guide marks above and below it.

## Images and diagrams

An image in Markdown is a block, shown as the others are (see Tables and code):
a placeholder in pivot and ticker, a line in the text in page and scroll. `b`
opens it, and what happens then depends on the terminal:

- Where the terminal draws images (kitty, ghostty, WezTerm; detected from the
  environment, and asked of the terminal when it can be), a PNG, JPEG or GIF is
  drawn in the reader, sized to fit. Esc or space removes it.
- Otherwise the file is opened in the system viewer (`open` on macOS,
  `xdg-open` on Linux, `termux-open` in Termux) and the reader waits until the
  viewer exits. A viewer that returns at once, as most do, brings the reader
  back at once; the block stays open until space resumes.
- With neither, the block shows the alt text and the path.

Paths are read from the document's directory; piped text has none, so its
relative images show an error. A missing, unreadable or corrupt file, a
directory, and a web address (osmo never goes to the network) show a short
error in the block instead; space still goes on. Diagrams (`mermaid`,
`plantuml` and `dot` fences) are not drawn: they open as source with a note of
the tool that would draw them.

## Config file

The reader reads `$XDG_CONFIG_HOME/osmo/config.json` (default
`~/.config/osmo/config.json`) when it starts. `osmo init` writes it with every
setting at its default, and `osmo config check` checks it. A setting comes from
the command line if a flag gives it (`--long`, `--layout`, `--theme`), else from the file,
else from the built-in default. A saved speed for a document still beats `wpm`,
and `mode` and `preset` only choose where the reader starts: the keys change
them from there.

A file that is broken stops the reader before it starts, with the message
`osmo config check` gives: the file, the line and the key. `--no-config` starts
without reading the file. With no home directory and no `XDG_CONFIG_HOME` the
reader runs on the defaults.

## Colors

Every color the reader draws is a number from 0 to 255 of the 256-color
palette, in the `colors` object of the config file: `word` (the word outside its
pivot letter), `pivot`, `guide`, `context`, `status`, `title`, and `keyword`,
`string`, `number` and `comment` in code blocks (`comment` also colors line
numbers and table rules). `word` alone may be -1, the terminal's own color, and
it is by default. A number outside the range stops the reader like any other
config error, naming the key. Bold, underline and reverse video are not colors
and cannot be changed.

`osmo colors` draws the 256 numbers, 16 to a row, each on its own color, then
lists the colors in use with their numbers. Without color (`NO_COLOR`, a dumb
terminal or `"color": "never"`) it prints the numbers as plain text. Where color
is off the reader ignores the `colors` object and stays plain.

The dim parts of the screen (guide marks, the words around the current one, the
status rows, the title, comments, line numbers and table rules) used to be the
terminal's faint attribute. They are now gray 244 by default, which reads on
light and dark backgrounds; set the keys to change it.

## Explorer

Bare `osmo` shows the files under the current directory, a level at a time,
directories first. Each file that osmo can read shows its word count and how far
you have read it (nothing for a file you have not opened, a percentage once you
have, `done` at the end). Dot files are left out, and so are symlinked
directories. The counts are made for the rows on the screen only. Choosing a
text file opens the reader on it, at its saved place; quitting the reader brings
you back to the list.

The list has three states, cycled with `a` and named in the title row: `text`
(the default: Markdown, plain text, JSON, EPUB books and empty files), `supported` (Markdown and EPUB books)
and `all` (every file). A file that is not text (binary, an image, a PDF, or
over 64 MiB) is only listed in `all`, and Enter opens it in the system viewer
(`xdg-open`, `open` or `termux-open`), or says there is none. The explorer
draws plain text without color unless color is on, so it works in Termux.

| Key | Does |
|---|---|
| j, k, down, up | move the cursor |
| g, G | first row, last row |
| l, right | open the directory; on an open one, move to its first row |
| h, left | close the directory; on a row inside one, go to the directory holding it; on a top-level row, go up to the parent folder |
| enter | open or close a directory; on `..`, go up; read a text file; open any other file in the system viewer |
| a | cycle what is listed: text, all, supported |
| / | filter the listed rows by name (see below) |
| f | find a file or folder anywhere under the root by fuzzy name |
| r | show the documents opened last, and back |
| q, ctrl+c | quit |

**Going up.** The title row ends with the folder being listed. `h` (or `left`)
on a top-level row that cannot be folded lists the folder above instead, with
the folder you were in open and under the cursor, so `l` goes back into it. A
`..` row at the top of the list does the same on Enter; it is not there at the
filesystem root. The show state, the filter and the folders you had open are
kept, and a parent that cannot be read gives a message and leaves the list as
it was. In an explorer opened from the reader, going up works the same and Esc
still goes back to the document. A folder that is a dot folder or reached
through a symlink is not listed in its parent, so the cursor cannot land on it.

**Filter.** `/` asks for text and cuts the listed rows to the names that hold
it, in any case, keeping the folders above a match. It looks only at the rows
that are listed, so open a folder to filter inside it. Enter keeps the filter
and goes back to the list; Esc clears it.

**Find.** `f` searches the whole tree, not only the open folders, as you type:
the letters of the query must appear in the name in order, and a run of letters
together, or a start of the name or of a word, ranks higher. Up and down choose,
Enter opens a file, or shows a folder in the tree, Esc goes back. It skips dot
folders, symlinked folders, `node_modules`, `vendor`, `__pycache__`, `target`,
`dist`, `build` and the plain folder names in the `.gitignore` at the root, goes
at most 8 folders down and lists the best 200.

**Recents.** `r` lists the last 20 documents you opened, newest first, from any
folder (files that are gone are left out). Enter opens one; `r` or Esc goes back
to the tree. Bare `osmo` then `r` then Enter resumes the last document.

These keys are fixed; they are not part of the keymap that can be changed.

### From the reader

| Key | Does |
|---|---|
| E | leave the document for the explorer, on the document's folder with the file selected; the same as `:explore` and `:Ex` |

`E` is a normal key of the keymap, so `:map explore ctrl+e` moves it. The place
is saved first. In an explorer opened this way `esc`, `q` and `ctrl+c` go back
to the document at the same word, with the layout, keys and settings you had
changed but not yet written, and nothing is written. Choosing a file there reads
that file instead, as usual. A document with no file (piped text) has no folder,
so `E` says so.

## Resume

osmo remembers the position and speed of each file you read and picks up there
the next time you open it. It saves when you quit and every 30 seconds, only
when something changed. The files are under `$XDG_STATE_HOME/osmo` (default
`~/.local/state/osmo`), one small JSON file per document, named by a hash of
the file's absolute path with symlinks resolved. Editing a file keeps its place
(a position past the new end is moved to the end); moving or renaming it starts
over. Writes go to a temporary file that is then renamed over the old one, so a
crash cannot leave a half-written file. A missing or corrupt state file just
means starting at the first word.

The last document is one more small file, `last.json`, in the same directory, holding the absolute path of the last file opened.

## Command line

| Key | Does |
|---|---|
| : | open the command line on the message row |

`:` pauses the reader and opens a prompt. Enter runs the line, esc cancels,
backspace and ctrl+u edit, up and down walk the lines already run, and ctrl+c
quits. Words are split at spaces; single or double quotes keep a space in a
word. Changes last until osmo quits unless `:w` saves them to the config file.
A line that is wrong changes nothing and says why on the message row.

| Command | Does |
|---|---|
| `:set wpm=400` | change a setting now; `:set a=1 b=2` changes both or neither |
| `:set wpm?` or `:set wpm` | show a setting's value |
| `:map action keys` | move an action to `keys` (`:map quit x "Z Z"`); `none` unbinds it; a clash is refused |
| `:map action` | show the keys of an action |
| `:map` | open the full list of keys |
| `:move pane edge` | move a pane to an edge or its own row, see Moving panes |
| `:resize pane +n` | make a pane bigger or smaller, see Moving panes |
| `:w` | save everything to the config file (the same as `:w --all`) |
| `:w -l -c -k -s` | save only the layout, the colors, the keys, or the other settings; flags can be combined |
| `:w -l -n work` or `:w -c -n night` | save the layout (preset and panes shown) or the colors under a name; `-n` goes with exactly one of `-l` and `-c` |
| `:set wpm=400 -w` | change a setting and save the part it belongs to |
| `:e!` | drop the changes since the start or the last save |
| `:q` | quit, saving the place as the quit key does; it warns instead while a `:set` or `:map` change is not saved |
| `:q!` | quit without saving the place or the changes |
| `:wq` | save as `:w` does, then quit; if the save fails it stays open and says why. Takes the same flags as `:w`, so `:wq -s` saves only the settings (`-n` is not allowed) |
| `:x` | like `:wq`, but writes only if a part asked for has unsaved changes |
| `:qa`, `:qa!`, `:wqa` | the same as `:q`, `:q!` and `:wq` |
| `:help` | open the full help |
| `:help commands` | explain every command, with an example each |
| `:help wpm` | say what a setting is and what it takes |

`:set` takes the keys of the config file (`wpm`, `mode`, `comma_mult`,
`colors.pivot`, `color`, `blocks.table` and the rest), with `layout` for
`preset`. Pacing is the timing keys, set one by one: `comma_mult`,
`clause_mult`, `long_sentence_words`, `sentence_mult`, `paragraph_mult`, `long_word_len`, `long_word_mult`,
`part_len` and `block_seconds`. The same limits as the file apply, and a
mistyped name gets a suggestion. Colors, mode, layout and pacing change on the
next frame. `alt_screen` is read at start, so changing it says so and waits for
the next start.

## Moving panes

| Key | Does |
|---|---|
| ctrl+wh, ctrl+wj, ctrl+wk, ctrl+wl | focus the pane left, below, above, right of the focused one (press ctrl+w, then the letter) |
| ctrl+wK, ctrl+wJ | give the focused pane a full-width row of its own at the top or bottom |
| ctrl+wH, ctrl+wL | put the focused pane at the left or right end of its row: it swaps with the pane there; a pane alone in its row joins the row above it (below it, for the top row) at that end |
| ctrl+w+, ctrl+w- | make the row of the focused pane one cell taller or shorter, as in vim; the whole row changes height, the reader's row too |
| ctrl+w>, ctrl+w< | make the focused pane one cell wider or narrower; only a pane that shares its row has a width, and a pane alone in its row says so on the message row |

A count typed before ctrl+w (`5` ctrl+w +) sets the step of any of the four. The reader cannot be resized itself, but its row can be made taller or shorter, and it always keeps its least size.

The screen is rows of panes, from top to bottom. Any of the reader, tree,
stats and keys can be alone in a full-width row, share a row with others, or
be stacked over them. A pane alone in a row takes the whole width, and the
rows without a fixed height (the keys row has one) share the height. A pane
that is hidden has its place too: when it is shown it appears where it was
put. The reader takes what the other panes leave, so it cannot be resized and
is always on the screen. If an arrangement leaves a pane or the reader without
room on a small terminal, the screen shows the layout's own places until the
terminal is big enough again, and the arrangement is kept. In the tabbed
layout the keys are a tab of the stats, so they do not move. Focusing the tree
gives it the keys, as `t` does; the other panes only take the focus, which
the message row names. The commands do the same by name:

| Command | Does |
|---|---|
| `:move tree right` | move a pane (`reader`, `tree`, `stats`, `keys`) to `left`, `right`, `up` (`top`) or `down` (`bottom`) |
| `:move tree row top` | the same as `up`: give the pane a row of its own at the top (`row bottom` for the bottom) |
| `:resize tree +5` | make the row of a pane 5 cells taller (a bare `5` too, and `height +5` says it by name); `-3` makes it shorter, never under 1 row |
| `:resize tree width +5` | make a pane 5 cells wider (`-3` narrower), never under 1 cell; a pane never takes the room the reader needs |

A number with no `height` or `width` is the height, the same as ctrl+w + and -. Before, it was the width of a pane in a shared row; use `width` for that now.

Choosing another layout (`tab`, `:set layout=…`) puts the panes back as that
layout has them. Moves last until osmo quits, unless `:w -l` saves them.

### Saving to the config file

`:w` changes only the keys whose value differs from the file's, in place: the
comments, the order and every other key stay as they are, and a file that is
not there yet is started from the template. The values are checked by the same
limits as when the file is read, and a keymap that clashes is refused, before
anything is written. The file is replaced all at once, so a failure leaves the
old one and says why on the message row; the reader keeps going. A file that
does not load is never written over: fix it (`osmo config check`) first.

The parts: `-l` is the layout (`preset`), `-c` the colors, `-k` the keys
section, `-s` every other setting, mode included. `:w` saves the mode, layout and keys
as the reader holds them now, however they got there, but not the speed the
speed keys chose (that is saved with the place in the document); `:set wpm=…`
and `-w` do save the speed. `-n name` writes a `layouts.name` entry (`preset` and the
`panes` shown: `tree`, `stats`, `keys`) or a `themes.name` entry (the color roles)
and changes nothing else. A layout cannot be named like a preset (`quiet`), since
that name would always mean the preset.

To use what was saved by name: `:set layout=work` and `:set theme=night` apply it
at once, `--layout work` and `--theme night` start with it, and the keys
`"layout": "work"` and `"theme": "night"` in the file make it the start. `layout`
takes a preset or a saved layout, and beats `preset`; `theme` beats `colors`. A
saved layout restores its preset, the panes it shows (none left out means the
preset's own) and the arrangement. An unknown name is an error that lists the
presets and the names saved in the file. `:set layout=work -w` saves the name as
the layout to start in; `:w -l` after the screen was changed by hand saves the
screen itself and drops the name, so the next start is not overridden by it.

`:w -l` also saves how panes were moved and resized (see Moving panes), in an
`arrange` object that is only there when the panes are not as the layout has
them: `"arrange": {"rows": [["tree"], ["reader", "stats"], ["keys"]], "grow": {"stats": 3}, "tall": {"tree": 4}, "height": {"reader": 12}}`.
`rows` lists the panes (`reader`, `tree`, `stats`, `keys`, each once) of each
row, from top to bottom and left to right; `grow` is the cells a pane in a
shared row was made wider or narrower by, `tall` the same for the height of a
pane alone in its row, each from -1000 to 1000; `height` is the height in
cells (1 to 1000) of a row that has other panes or holds the reader, under the
pane that was resized, and it is dropped when a move changes the row's panes. The reader starts with them,
and choosing another layout forgets them. A named layout takes the same
`arrange` member. Panes that are one row of the tree, reader and stats with the
keys row above or below it are still written as before, with `row`, `keys_top`
and `grow` (where `grow.keys` is the height of the keys row), so that older
files and older versions of osmo read them; files saved before rows load as
they did.

`:e!` goes back to the settings, keys, mode and layout of the start, or of the last
save. Quitting warns only for what `:set` and `:map` changed, not for a layout
or mode picked with a key; `:w` saves those too. Under `--no-config`, or with
no place for the file, `:w` says so and quitting does not warn.

When the quit key warns of unsaved changes, it says so and that pressing the quit key
again quits without saving. Only the very next key counts: any other key cancels
the offer and does what it normally does, and the warning comes back on the next quit.
The key is whatever is bound to quit. `:q` does not take the offer; it names `:q!`.

## Use as a library

The document model is a Go package: `github.com/charlesrobsampson/osmo/doc` turns
text, Markdown and files into a read-only document of words, sentences, paragraphs,
headings and blocks, and `github.com/charlesrobsampson/osmo/doc/convo` does the same
for agent conversations. `github.com/charlesrobsampson/osmo/edit` opens the user's
editor for a draft, and `github.com/charlesrobsampson/osmo/reader` is the reader as a
Bubble Tea component for a host program's pane. What is public and stable, and how
versions are told, is in [docs/api.md](docs/api.md).

## Changing keys

A keymap is a preset with some actions moved. `home` is the keys in the tables
above; `vim` is home with `w` and `b` for the next and previous heading, `(`
and `)` for the previous and next sentence besides `h` and `l`, and `Z Z` to
quit besides `q`, `'` for the mark jump besides `,` and `ctrl+o` for the jump back.
`thumb` is home with the keys for a reading thumb: `space` plays, the arrows
step by sentence (left, right) and change speed (up, down), `b` and `n` are the
hold keys, `enter` is the next search match and `N` the previous. It pairs with
click-to-play, which a preset cannot switch on: set `OSMO_CLICK_PLAY=1` or the
config option. `lefty` puts every action on keys the left hand reaches on a
QWERTY keyboard, so the right hand stays on the mouse (wheel, clicks); it does
not switch click-to-play on either. Run `osmo keys` with it to see the keys.
Choose one, and move actions, in the `keys` object of the
config file (`osmo init` shows it as a comment):

```
"keys": {
  "preset": "vim",
  "bind": { "play_pause": ["space", "p"], "faster": [] }
}
```

`bind` gives an action the keys it has, in place of the preset's; an empty list
leaves it without a key. A key is written as in the tables: `j`, `G`, `space`,
`ctrl+c`, and two or more separated by a space for a sequence, `g g`. Action
names are the ones `osmo keys` prints.

A keymap with a clash is refused, and the message names both actions: a key
bound to two actions (`"q" is bound to both quit and play_pause`), or a key that
is also the start of a longer one (`"g" (search) is the start of "g g" (top)`),
which the longer could never be reached through. `osmo keys` prints every key
by feature, then every clash on standard error, and exits 1 when there is one.
The reader builds its keys from the same section when it starts. With a clash,
an unknown preset or action, or a key osmo cannot read, it prints the message
and does not start; `osmo config check` reports the same errors; `--no-config` ignores the section along with the rest of the file.

## More documentation

- [docs/conversation-format.md](docs/conversation-format.md): the turn-marker and JSON-lines conversation formats that `--follow` and `converse` read.
- [docs/stream-json.md](docs/stream-json.md): talking to an agent with `osmo converse -- command`.
- [docs/agent.md](docs/agent.md): `osmo agent`, its profiles and how sessions are found.
- [docs/formats.md](docs/formats.md): what each input format gives.
- [docs/api.md](docs/api.md): using osmo as Go packages.

License: MIT
