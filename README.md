# osmo

A terminal reader that shows text one word at a time in a fixed spot, at a speed you choose, so your eyes never have to track across lines.

Status: work in progress. Nothing to use yet.

## Usage

```
osmo [flags] [path]

  -c           continue: resume the last document
  --follow     keep reading as the input grows
  --version    print the version and exit
  --help       show this help
```

Flags go before the path. A path cannot be combined with `-c`. For now the
command only parses its arguments and does nothing else.
