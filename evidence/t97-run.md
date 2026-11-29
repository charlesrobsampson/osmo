# T97 manual run

Built binary, run in tmux (90x24), `NO_COLOR` unset, an editor script standing in for the person's editor. `claude` is 2.1.332.

## Real `claude`, no login

The development environment has no Claude login, so only the failure path of a real child could be run. A tool-using session, a real permission request and a real question were **not** recorded; the shapes for them come from the SDK form (see `docs/stream-json.md`), and the steps for a person with a login are in the ticket's manual tests.

```
osmo converse -- claude -p --input-format stream-json --output-format stream-json --verbose \
  --include-partial-messages --replay-user-messages --permission-prompts host \
  --permission-mode manual --model haiku
```

Reply key, reply `say hi`:

```
converse
 from: user
 say hi
 from: agent
 Not logged in · Please run /login
 from: footer
 success · 100ms · $0.0000 Not logged in · Please run /login
300 wpm · 0% · 0:09 left
reply sent · 2 new turns
```

The reply reached the real child as a user message, the child's answer came back as an `agent` turn, its `result` event as the footer. (The footer in this capture is from before it said `error` for an `is_error` result.)

## Stand-in child (`evidence/fakeclaude.sh`)

A shell script that speaks the same lines: streams text, calls `Bash`, asks `can_use_tool`, waits for the answer, then returns a result. Reply `list the files`, then reply `y`:

```
converse
 from: user
 list the files
 from: agent
 I will list the files.
 from: tool
 Bash ls -la
300 wpm · 0% · 0:10 + 2 blocks left
reply sent · 3 new turns
```

The child was blocked on the permission. After the reply `y`:

```
reply sent · 8 new turns
```

and the line the child read was

```
{"response":{"request_id":"r1","response":{"behavior":"allow","updatedInput":{"command":"ls -la"}},"subtype":"success"},"type":"control_response"}
```

The tool result, the final text, the unknown `future_event` (as a `raw` turn) and the footer followed.
