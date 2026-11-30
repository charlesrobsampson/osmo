# Talking to an agent: `osmo converse -- <cmd>`

`osmo converse [flags] -- <command> [args...]` starts the command with pipes and talks to it in the stream-json form of Claude Code: one JSON event per line on its standard output, one JSON message per line on its standard input, one long-lived process for the whole conversation (no `--resume` per reply). The arguments after `--` reach the command untouched: they are quoted and run as `exec 'cmd' 'arg' ...` by `sh -c`, so they are never split or expanded; like `--lines` this needs `sh`. `internal/converse` (`NewStreamJSON`) is the only place that knows this form; the reader sees the plain text conversation form (see `conversation-format.md`).

`osmo agent claude` builds this command line itself, with `--permission-prompt-tool stdio` in place of `--permission-prompts host`; see `agent.md`.

## The command

The command jybe passes is

```
claude -p --input-format stream-json --output-format stream-json --verbose \
  --include-partial-messages --replay-user-messages \
  --permission-prompts host --permission-mode <mode> --allowedTools <list> --model <m>
```

- `--input-format stream-json --output-format stream-json --verbose` are required together: stream-json output needs `--verbose` with `-p`.
- `--include-partial-messages` makes text arrive as deltas while it is written. Without it the full message arrives once and is shown at once.
- `--replay-user-messages` echoes what osmo sends. osmo already shows a reply when it sends it, so the echo is ignored.
- `--permission-prompts host` makes the child ask osmo about every tool use that needs permission (`control_request`) and wait. `none` denies those uses on its own; osmo then shows them as `denied` turns.
- `--permission-mode` and `--allowedTools` decide what needs asking in the first place.

## What was checked, and how

The `claude` 2.1.332 in the development environment was run with the command above. The environment has no login, so the child answered `Not logged in` and no session with tool calls could be recorded. What this gave, as seen:

- `{"type":"system","subtype":"init",...}` and `{"type":"system","subtype":"status",...}` first; `init` carries `session_id`, `model`, `permissionMode`, `tools`.
- A `{"type":"user","message":{"role":"user","content":"<text>"},...}` echo of the message that was sent. A plain string is accepted as `content`.
- `{"type":"assistant","message":{"id","role","model","content":[{"type":"text","text":...}]},"parent_tool_use_id":null,...}`.
- `{"type":"result","subtype":"success","is_error":...,"duration_ms","total_cost_usd","stop_reason","permission_denials":[],"usage":{...},...}` last, one per message the child finished. An API failure arrives as `is_error: true` with the failure in `result`.
- Message shapes the child reads from `--help` and its own error strings: `--permission-prompts` takes `host` or `none`; a `can_use_tool` answer is `{behavior: "allow", updatedInput?: object}` or `{behavior: "deny", message: string}`, and an allow whose `updatedInput` is not an object is refused.

The shapes below that could not be recorded from a live session (`control_request`, `stream_event`, the interrupt request) follow the documented Claude Code SDK form and the strings in the binary; they are **not** verified against a live tool-using session. The tests use scripted children written to those shapes, and `evidence/` has the manual run and what is left for a person with a login.

## Events osmo reads

| Event | What osmo does |
|---|---|
| `stream_event` with `content_block_delta` / `text_delta` | adds the text to the open `agent` turn |
| `stream_event` with `thinking_delta` | adds it to a `thinking` turn, only when thinking is shown |
| `stream_event` `message_start` | text of this message comes as deltas, so the full `assistant` message is not shown again |
| `stream_event` `message_stop` | writes the held last line |
| other `stream_event` | ignored |
| `assistant` message | `text` and `thinking` blocks unless they came as deltas; every `tool_use` block becomes a `tool` turn |
| `user` message with `tool_result` blocks | a `# result` section in the open `tool` turn (`# result (error)` when `is_error`) |
| `control_request` `can_use_tool` | a `permission` turn, or a `question` turn for the `AskUserQuestion` tool |
| `control_request` of any other kind | answered at once with an error response so the child never waits, and kept as `raw` |
| `control_cancel_request` | forgets the open request |
| `result` | `denied` turns for denials osmo did not answer itself, then a `footer` turn |
| `system` `init` | kept as the agent's info (mode, model, commands, skills, tools), see `agent.md` |
| `control_response` | the answer to a `set_permission_mode` or `set_model` request of osmo's: the mode or model changes on `success` and the status row says the reason on `error`. An answer to anything else is ignored |
| other `system`, `rate_limit_event`, `keep_alive`, `user` echoes | ignored |
| anything else, and any line that is not JSON | a `raw` turn holding the line; never fatal |

Events with a `parent_tool_use_id` (a sub-agent's deltas) are not shown as text.

## Turns

| Role | Content |
|---|---|
| `user` | a reply, as sent |
| `agent` | the agent's text, streamed line by line (the reader holds back the last unfinished line) |
| `tool` | one line, `` `Tool` main field of the input ``, then the whole input as a `json` block (open it with `b`), then `# result` sections that collapse under it |
| `thinking` | hidden by default |
| `permission` | the tool, its input, `Allow? Reply y or n.` |
| `question` | the numbered questions and their options |
| `denied` | a tool use the child refused without asking the person |
| `footer` | stop reason, duration and cost; `error` and the message when the result is an error; `the agent ended` when the child's output ends mid-turn or the child failed, followed by its exit status and the first line it wrote to its standard error (`the agent ended: exit status 3: broken`). A command that does not exist is refused before the reader opens (`osmo: converse: x: not found`, exit code 1), found with the path lookup and not from the shell's message, so it reads the same on every host |
| `raw` | an event osmo does not know |

A line of speech or output that would read as a turn marker gets one leading space. A fence in a tool turn is longer than any run of backticks inside it.

## Replying

The reply key sends the person's text. What it does depends on where the agent is:

- **A permission is open**: `y`, `yes`, `allow` or `ok` as the first word allows (the tool's own input goes back as `updatedInput`); a number picks one of the `permission_suggestions` the request came with (allow, with the suggestion as `updatedPermissions`); `n`, `no` or `deny` denies, and the whole reply is the message the agent sees (`no, use rm -i`). Anything else is refused with a message and the request stays open. The agent stays blocked until it is answered.
- **A question is open**: one line per question; a number picks that option, any other text is the answer. The answers go back in `updatedInput.answers`, keyed by question text, with the original `questions`.
- **The agent is answering**: the reply is queued and not yet in the conversation (the status row says `reply pending`). One queued reply is sent after each `result`.
- **Otherwise**: sent as a user message, and shown as a `user` turn.
- **`/command` that only works in the agent's terminal screen** (the `terminal_slash_commands` of its `init`) is refused and not sent.
- **`!` first** interrupts (the interrupt key and `:interrupt` do the same with no text after it): an open request is denied with `interrupt`, the partial `agent` or `thinking` text gets a last line `[interrupted]`, the child gets an `interrupt` control request, the queue is dropped, and the rest of the reply is sent at once. A bare `!` is refused.
- A reply, an answer or an interrupt changes nothing until it has been written to the child: if the write fails or times out the request stays open and the reply key says so, so the same answer can be tried again.
- Results are counted: every message sent expects one `result`. After `!` the interrupted turn is expected to end with a `result` of its own before the new message's, and a queued reply is only released when none is outstanding. This is how the SDK behaves as far as is known; it is not verified live, and an agent that ends an interrupted turn without a `result` leaves later replies queued until another `!`.
- While replies are queued the status row says `reply pending`.
- After the child has ended no reply can be sent; the reply key says so. Replies that were queued and never sent are shown as `user` turns before the footer, which says how many were not sent.

## Thinking

Thinking is shown when `follow.show` is `all` (the same setting and `:set follow.show=...` that show tool calls and thinking in agent transcripts) and hidden otherwise. The setting applies to what comes after it is changed; thinking that was hidden when it arrived is not kept.

## `--resume <file>`

Shows a conversation file (turn markers or JSON lines) before the agent speaks. It is only shown: it is not sent to the child, and the child's own memory of earlier turns is whatever its command makes of it (`--resume <session>` inside the command is the way to carry that).

## Logging

With `OSMO_LOG` set (the log file is in the state directory, which is created when needed), osmo logs at debug level the count of each kind of event, the number of queued replies and the duration and size of each reply, and never any text.
