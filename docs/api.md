# Using osmo as a library

osmo's document model is a Go package other programs can import:

| Import path | What it is |
|---|---|
| `github.com/charlesrobsampson/osmo/doc` | Documents from plain text and Markdown: words, sentences, paragraphs, headings with levels and parents, and table, code, image and diagram blocks. Reading from bytes, a reader or a file, and telling what a file is. |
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

Public means these two packages, and only the exported names in them. The list of
those names is `doc/testdata/api.golden`; a test fails when it changes, so a change
to the surface is always a reviewed change to that file.

- `doc.Document` is read-only. It has no exported fields; reads go through
  `WordCount`, `Word`, `WordText`, `Sentence`, `Paragraph`, `Heading`, `Block`,
  their counts, `SentenceOf`, `ParagraphOf`, and the walks `Words`, `Sentences`,
  `Paragraphs`, `Headings`, `Blocks`. A document never changes after it is
  returned, so it may be read from several goroutines.
- `doc.Word`, `Span`, `Heading` and `Block` are plain values. Changing a copy changes
  nothing. A heading's `Parent` is the index of an earlier heading with a lower
  level, or -1.
- `doc.Read`, `Load`, `Open`, `ParseText`, `ParseMarkdown`, `FormatOf`, `Detect`,
  `UnsupportedKind`, `LooksLikeText` and the limits `MaxSize` and `SniffBytes`.
  Errors match `ErrUnsupported`, `ErrTooLarge` and `ErrNoInput` with `errors.Is`;
  their wording is for people and is not part of the contract.
- `doc.Builder` joins documents section by section (`Section`, `Clone`, `Build`).
  It is the only mutable public type and is surface to keep stable: `convo` uses it,
  and so can a host that assembles its own sections. It is not safe for concurrent
  use.
- `convo.Parse`, `Follower`, `Format`, `Turn`, `Problem`, `Result` (read through
  `Doc`, `Turns`, `TurnCount`, `Problems`) and `MaxInput`.

The public packages import only the standard library and goldmark. They never write
to the terminal, read the environment or the home directory, or start goroutines;
tests check the imports and the calls.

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
