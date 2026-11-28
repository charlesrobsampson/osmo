# Conversation format

An agent conversation is a list of turns. Each turn has a role, some text, and optionally an id and a flag saying the agent needs a decision. osmo reads two forms, and `internal/convo` turns either into a `doc.Document` in which every turn is a level-1 section titled with its role, so section navigation works on a conversation.

## Plain text with turn markers

A marker is a line that is exactly

```
=== role ===
```

optionally with attributes between the role and the closing `===`:

```
=== agent id=t12 decision ===
```

- `role` is one word, free text (`user`, `agent`, `tool`, ...). It is kept as written. A marker with two words before the attributes (`=== my agent ===`) is reported as a problem and read as text; roles with spaces are possible only in JSON lines.
- `id=value` sets the turn's id. The value has no spaces and is not empty.
- `decision` sets `needs_decision`.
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

Unknown fields are ignored, so producers can add their own. Blank lines are skipped.

```
{"role":"user","text":"Can you remove the old cache?"}
{"role":"agent","id":"a1","needs_decision":true,"text":"It holds 2 GB. Shall I delete it?","tokens":41}
```

## Choosing the form

`convo.Auto` tries JSON lines when the first non-blank line starts with `{`, and reads plain text otherwise. If it tried JSON lines and no line is a turn, it reads the input as plain text instead, so a pasted log or code that happens to start with `{` is not lost. A caller can force `convo.Text` or `convo.JSONL`. Forced as plain text, a JSON line is just text.

## Text, words and sections

- The text of a turn is read as plain text (not Markdown) by the same parser as any other plain text file: words are runs of non-whitespace, a blank line starts a paragraph, and a turn always ends its last sentence and paragraph.
- Each turn becomes one heading of level 1 with the role as its title. The role is not a word to read; the heading's position is the turn's first word (the next turn's, for an empty turn).
- `Result.Turns` gives, per turn, the role, id, `needs_decision`, the heading index and the span of words. The document itself carries no id or flag.
- Invalid UTF-8 becomes U+FFFD. CRLF and CR count as newlines.

## Bad input

Parsing never stops for a malformed line. `Result.Problems` lists each unusable line with its 1-based line number and a fixed reason that never repeats the line, so it is safe to log. In JSON lines a line is unusable when it is not a JSON object, has a field of the wrong type, or lacks `role` or `text`; it is skipped and the turns around it are kept.

`Parse` returns an error only when the read fails or the input is longer than 64 MiB. There is no limit on the length of one line or one turn inside that.

## Compatibility

New optional JSON fields and new attributes will not break existing readers of this version for JSON lines (unknown fields are ignored). A marker attribute a reader does not know is a problem in this version, so the plain text form gains attributes only with a new version of this document.
