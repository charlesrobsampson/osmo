# osmo

A terminal reader that shows text one word at a time in a fixed spot, at a speed you choose, so your eyes never have to track across lines.

Status: work in progress. `osmo file.md` opens the reader screen; the other flags are not wired yet.

## Usage

```
osmo [flags] [path]

  -c           continue: resume the last document
  --follow     keep reading as the input grows
  --version    print the version and exit
  --help       show this help
```

Flags go before the path. A path cannot be combined with `-c`.

`osmo file.md` shows the reader: the current word in the middle of the screen
with its pivot letter on a fixed column, and one status line at the bottom with
the current heading, the speed, how far along you are and the time left. It
starts paused. Files ending in `.md` or `.markdown` are read as Markdown, any
other file as plain text. The reader needs a terminal.

| Key | Does |
|---|---|
| space | play or pause |
| q, ctrl+c | quit |

On a terminal with no color (`TERM` unset or `dumb`, or `NO_COLOR` set) the
screen is plain text with the same layout, and the alternate screen is not
used. The pivot letter is then marked only by the guide marks above and below it.

The Bubble Tea library asks the terminal for its background color when the
program starts, before osmo's own code runs. A terminal that never answers makes
every start wait about five seconds, `osmo --version` and `osmo --help` included.
`TERM=dumb` or a piped input or output skips the question.
