# Conversation format

An agent conversation is a list of turns. Each turn has a role, some text, and optionally an id and a flag saying the agent needs a decision. osmo reads two forms, and `doc/convo` turns either into a `doc.Document` in which every turn is a level-1 section titled with its role, so section navigation works on a conversation. The text of a turn is Markdown, and the headings in it are sections nested under the turn.

## Plain text with turn markers

A marker is a line that is exactly

```
=== role ===
```

optionally with attributes between the role and the closing `===`:

```
=== agent id=t12 name=claude decision ===
```

- `role` is one word, free text (`user`, `agent`, `tool`, ...). It is kept as written. A marker with two words before the attributes (`=== my agent ===`) is reported as a problem and read as text; roles with spaces are possible only in JSON lines.
- `id=value` sets the turn's id. The value has no spaces and is not empty.
- `name=value` sets the speaker's display name (see Who spoke). The value has no spaces and is not empty. It is plain text, never Markdown. Given twice, as for `id=`, the last one wins.
- `decision` sets `needs_decision`.
- `time=value` or `date=value` sets when the turn was said, as an RFC 3339 time with no spaces (`time=2026-12-01T14:32:05Z`). Any other value is no time, not a problem. Turns with no time show none in the tree and the reader.
- Everything up to the next marker is the turn's text. Trailing spaces on a marker line are ignored; leading spaces make it ordinary text.
- A line that opens with `=== ` and closes with ` ===` but has anything else after the role is reported as a problem and read as text.
- Anything else that merely looks like a marker (`=== x`, `==== x ====`, `=== ===`) is text and is not reported.
- Text before the first marker is a turn with the role `text`, so a pasted log reads as one section. Blank lines there are ignored. A written `=== text ===` marker is a real turn and is kept even when empty.

```
=== user ===
Can you remove the old cache?

=== agent id=a1 decision ===
It holds 2 GB. Shall I delete it?
```

## JSON lines

One JSON object per line:

| Field | Type | |
|---|---|---|
| `role` | string | required, not empty |
| `text` | string | required, may be empty |
| `needs_decision` | bool | optional, default false |
| `id` | string | optional |
| `name` | string | optional, the speaker's display name; plain text |
| `timestamp` | string | optional, an RFC 3339 time such as `2026-12-01T14:32:05Z`; anything else is read as no time |

Unknown fields are ignored, so producers can add their own. Blank lines are skipped.

```
{"role":"user","text":"Can you remove the old cache?"}
{"role":"agent","id":"a1","needs_decision":true,"text":"It holds 2 GB. Shall I delete it?","tokens":41}
```

## Choosing the form

`convo.Auto` tries JSON lines when the first non-blank line starts with `{`, and reads plain text otherwise. If it tried JSON lines and no line is a turn, it reads the input as plain text instead, so a pasted log or code that happens to start with `{` is not lost. A caller can force `convo.Text` or `convo.JSONL`. Forced as plain text, a JSON line is just text.

## Who spoke

Each turn has a speaker, `Turn.Speaker`: the name the turn gives (`name=` in a marker, `name` in a JSON line, or the name an adapter finds, which for Claude Code is `claude` for the agent when the model id starts with `claude-`), else `Options.Names[role]` (`follow.names` in the config), else the role as written. An adapter's name is a default: the names in `Options.Names` win over it, and a name written in the conversation wins over both. Blank names are ignored and whitespace in a name is collapsed to single spaces. A role that is not `user` or `agent` (`commodore`) is its own name. osmo never invents a name for the person: transcripts do not carry it, so it comes from the file or the config. The heading of the turn stays the role.

`Options.Speaker` says how the speaker reaches the reader:

- `SpeakerWords` (`follow.speaker = "words"`, the config default): the turn opens with the words `from: <name>`, a paragraph of its own, so there is a short pause before the speech. They are words like any other: counted in the stats, timed, found by search, and part of `Turn.Words`; the turn's heading is at `from:`, and a turn with no text of its own is just those words. The name is not read as Markdown (`*a*` stays `*a*`).
- `SpeakerLabel`: the words are the turn's own. The reader shows `from: <name>` as a line above the word, not as a word.
- `SpeakerOff` (the zero value, so a program that does not ask gets the words it always got): nothing is added. `Turn.Speaker` is set in every mode.

The two forms give equal documents for the same conversation.

## Text, words and sections

- The text of a turn is read as Markdown by the same parser as a `.md` file, so a turn looks like it does in the chat: headings, lists, code blocks, tables, emphasis, links and images behave as in a Markdown document, and tables, code and images are blocks with no words that pause as elsewhere. A turn always ends its last sentence and paragraph, and each turn is read on its own: an unclosed code fence, table or quote ends with its turn and never reaches the next one. A YAML front matter block at the very start of a turn is dropped, as in a `.md` file.
- Turn markers are found before Markdown is read, so a marker line inside a code fence still starts a new turn and ends the fence.
- Each turn becomes one heading of level 1 with the role as its title. The role is not a word to read; the heading's position is the turn's first word (the next turn's, for an empty turn, unless the speaker is said in words: then it is `from:`).
- A heading inside a turn becomes a section nested under that turn. Its level shifts down by one so it sits below the turn (`#` is level 2, `##` level 3), capped at level 6: `#####` and `######` in a turn are both level 6 and are siblings. Headings never nest across turns. A turn that is only a heading has the turn's heading and its own at the same position.
- `Result.Turns` gives, per turn, the role, the speaker, id, `Time` (zero when unknown), `needs_decision`, the heading index and the span of words. The document itself carries no id or flag.
- Invalid UTF-8 becomes U+FFFD. CRLF and CR count as newlines.

## Bad input

Parsing never stops for a malformed line. `Result.Problems` lists each unusable line with its 1-based line number and a fixed reason that never repeats the line, so it is safe to log. In JSON lines a line is unusable when it is not a JSON object, has a field of the wrong type, or lacks `role` or `text`; it is skipped and the turns around it are kept.

`Parse` returns an error only when the read fails or the input is longer than 64 MiB. There is no limit on the length of one line or one turn inside that.

## Following a conversation

`osmo --follow` reads a conversation that is still being written, from a file or from a pipe, in either form above (`convo.Follower` is the reader behind it).

- Only complete lines count. A last line without its newline is held back until the newline arrives or the stream ends, so a word is never shown half written. Words already read keep their positions when more text arrives: only the open last turn is read again.
- A file that gets shorter, or is replaced by another file (rotation), starts over: the reader keeps a valid place, clamped to the new text, and reads on from the new content. The last lines of the old file are read before the new file is.
- A pipe that closes ends the stream: the held-back line is added, the status row says `ended`, and the reader stays open.
- Input is limited to 64 MiB, as for a file; following stops with a message past that.
- Which turn needs a decision: a turn says so itself (`decision` in a marker, `"needs_decision": true`), and what it says always wins, `"needs_decision": false` included. A turn that says nothing and whose role is not `user` is guessed to need one when its text matches one of the regular expressions in the config's `follow.patterns`. A guess is marked `?` in the tree, and what the author said `!`, each in its own color (`colors.guess`, `colors.decision`).

## Replying

The reader's reply key (`a`; `convo.AppendReply` is the code behind it) adds one turn to the end of a conversation file, in the form the file is in. The file is opened for appending and the turn goes out in one write of whole lines, so a reader that is following the file sees the turn complete or not at all, and the bytes before it are never changed. A reply is a turn like any other: followers read it back with its role, id and text.

- The form is the file's: with `convo.Auto`, JSON lines when the first non-blank line starts with `{` and some line is a turn, plain text otherwise; an empty file is plain text. A caller can force `convo.Text` or `convo.JSONL`.
- Turn markers: a blank line (unless there is one already), `=== role id=<id> ===`, the text, and a newline. A line of the reply that would read as a marker (`=== x ===`, even one that is a problem) gets one leading space, so it stays text.
- JSON lines: one line with `role`, `id` and `text`.
- A file that does not end in a newline gets one first, in the same write.
- The text loses trailing blank lines and spaces; a reply with no text is refused (`ErrEmptyReply`). The role is one word in turn markers (`ErrBadRole` otherwise); in JSON lines it can have spaces.
- The id is the first letter of the role, lowercased, and the number after the highest number of that letter among the ids in the file (`charles` with `c1` and `c7` gets `c8`; with none, `c1`). It is also never an id the file already has. The file is read when the reply is written, not when it was opened, so turns added by others meanwhile count. Two writers appending at the very same moment can still choose the same id: there is no lock.
- A transcript of a tool read through an adapter (Claude Code's sessions, or a tool from the config) is refused with `ErrReadOnly`: only that tool writes it. `convo.CanReply` says so before anything is written.

### Replies through another program

`osmo converse` does not append to the file: it hands the reply to a command (`--send`) on its standard input, and that command writes the turn, so a thread tool allocates the ids and the file stays in the form above. The turn comes back through the follower like any other. With `--lines`, osmo itself builds the conversation in the plain text form from a program's output: a turn with the role `agent` for the lines it writes, and a turn with the role `user` for each reply, so a line of speech that would read as a turn marker gets one leading space.

## Agent transcripts

Tools that write their own transcript lines are read through an adapter, a value the caller passes in (`convo.Options.Adapters`); osmo keeps no list of them. An adapter has a name, a check on the first non-blank line saying whether the input is this tool's, and a function from one line to a `Record`: a role (empty continues the open turn), an id and parts. A part is text, thinking, a tool call (with the tool's name) or a tool result, and its text is read as Markdown.

- Records with the same role and a non-empty id, and records with an empty role, join the open turn, so a tool that writes one line per content block gives one turn.
- A turn's own text parts come first and are the turn's text. Each other part shown is a level-2 section nested under the turn titled `thinking`, `tool: <name>` or `result`; headings inside it nest below that. The turn's span of words covers its parts.
- `Options.Show` (`follow.show` in the config) chooses what is read: `ShowText` (only text parts), `ShowTools` (and calls and results) or `ShowAll` (and thinking). A turn with nothing left to show is left out. `Follower.SetShow` changes it for what was read already.
- An adapter returns `ErrSkip` for a valid record of a kind it does not read; these are counted in `Result.Skipped`. Any other error is a problem with the line number; a `*RecordError` sets its reason, other errors get a fixed one, and no reason repeats the line.
- With `Auto`, adapters are asked in the order given before JSON lines and plain text. `Options.Adapter` forces one by name. Because the choice is made from the first non-blank line, how the bytes arrive never changes it.
- `convo.ClaudeCode()` reads Claude Code's session files: user and assistant text are turns (assistant lines with the same message id are one turn); tool use, tool result and thinking are parts; system reminders and other injected text in user messages, meta records and side-chain records are dropped; other record types are skipped and counted. A tool call shows one line: the command, path or similar main field of its input, never the whole input.
- `convo.NewMapping` builds an adapter from dotted field paths, as the config's `adapters` section does.

## Compatibility

New optional JSON fields and new attributes will not break existing readers of this version for JSON lines (unknown fields are ignored). A marker attribute a reader does not know is a problem in this version, so the plain text form gains attributes only with a new version of this document: `name=` is the one added by this version, and a reader that predates it reads a marker with `name=` as text and reports it.

Text that earlier versions read literally is read as Markdown from this version: `#`, `*`, `_`, backticks, `|` and similar characters in a turn change the words and can become headings or blocks. The turn markers, JSON fields, turn ids and the turn and word spans in `Result.Turns` are unchanged.
