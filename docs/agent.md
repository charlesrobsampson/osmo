# Talking to an agent CLI: `osmo agent`

```
osmo agent <cli> [session|latest] [--speed] [--no-config] [-- words for the cli]
osmo --follow <cli> [session|latest]
```

`<cli>` is the name of a profile. A profile is how to run an agent CLI through `osmo converse`: the command, how to resume a session, how to find a session's file and how to speak to the command. `osmo agent` finds the profile and the session, builds the command line and then does what `converse` does (see `stream-json.md`); the reader, the reply key and the status row are the same.

- `osmo agent claude` starts a new session.
- `osmo agent claude <sessionId>` resumes that session of the current folder's project.
- `osmo agent claude latest` resumes the newest session of the current folder's project.
- Words after `--` go to the CLI after everything the profile adds (`osmo agent claude latest -- --model haiku`).
- `--speed` starts in pivot mode; without it the conversation opens in page mode.
- `osmo --follow claude [id|latest]` only reads the session's file, in the `claude-code` format, like `osmo --follow <file>`; nothing is started and replies are not possible. Without an id it is `latest`. A file or folder that exists with the profile's name is followed instead, and `--format` beats the profile's format.

## The Claude profile

Built in:

```
claude -p --input-format stream-json --output-format stream-json --verbose \
  --include-partial-messages --permission-prompt-tool stdio [--resume <id>]
```

`--permission-prompt-tool stdio` is what makes the child ask osmo about each tool use (`can_use_tool`); `--permission-prompts host` alone only denies them. The session's transcript is shown first, then the agent's answers.

Sessions are the files `~/.claude/projects/<folder>/<id>.jsonl`, where `<folder>` is the working directory with every `/` and `.` turned into `-`. `claude -p --resume` keeps the session id and the history, but it was only checked from the folder the session was made in, so osmo looks in the project of the folder it is started in (the folder name with `/` and `.` as `-`, which was checked; or, when that folder does not exist, with every character that is not a letter or digit as `-`, which is how Claude Code is believed to name it for paths with `_`, spaces or non-ASCII letters but was not checked) and, when there is nothing, names the folder it searched (and says when the id exists in another folder's project).

Close an interactive Claude session before resuming it here: two writers would diverge. osmo does not know the child's wording for this; when an agent that was started on a session ends (with a `stream-json` or `lines` profile), it prints the child's exit status and first line of error, and then says to check for an open session.

## Profiles in the config

`agent.profiles.<name>` in the config file adds a profile, or replaces the built-in one of the same name:

```jsonc
"agent": {
  "profiles": {
    "mine": {
      "command": ["my-agent", "--chat"],        // the program and its fixed flags
      "resume": ["--continue", "{session}"],    // added with a session; {session} is the id
      "protocol": "lines",                      // stream-json, lines or adapter
      "transcripts": "{home}/.mine/{project}",  // where sessions are: optional
      "format": "claude-code"                   // how a session file is read: optional, with transcripts
    },
    "other": {
      "command": ["other-agent"],
      "protocol": "adapter",
      "adapter": "other-to-osmo"                // reads the agent's output, writes the conversation form
    }
  }
}
```

| Key | Meaning |
|---|---|
| `command` | list of words; the first is the program. Run through `sh -c`, every word quoted |
| `resume` | words added when a session is given; one must be `{session}` |
| `protocol` | `stream-json`: Claude Code's stream (`converse -- cmd`). `lines`: each output line is an answer, each reply a line on its input (`converse --lines`). `adapter`: the command's output is piped through `adapter` and what that writes is shown as the conversation in the plain text form (`conversation-format.md`); replies are a line on the command's input |
| `adapter` | for `protocol: adapter`: a shell command that reads the agent's output and writes turns |
| `transcripts` | the folder of one project's sessions; `{home}` and `{project}` (the working directory with `/` and `.` as `-`) are filled in. A session is `<id>.jsonl` in it. Without it, `latest` and `--follow` do not work, and a session id is passed to `resume` as it is |
| `format` | a conversation format that reads the session files: `claude-code` or an adapter in the config's `adapters` |

The transcript is shown before the agent speaks only with `stream-json`. `osmo config check` names the line and key of a profile that does not make sense: no command, an unknown protocol, a `resume` without `{session}`, an `adapter` that does not go with the protocol.

## A second profile: fakeagent

`examples/fakeagent` is a scripted agent CLI. It is not Claude Code and its output is not stream-json, so it shows what a profile of another CLI looks like: the profile uses `protocol: adapter` and a small adapter command. It is a config example only; nothing about it is built in.

```
go build -o fakeagent ./examples/fakeagent    # put the binary on your PATH
osmo agent fakeagent
```

```json
{
  "agent": {
    "profiles": {
      "fakeagent": {
        "command": ["fakeagent"],
        "protocol": "adapter",
        "adapter": "fakeagent adapter"
      }
    }
  }
}
```

`fakeagent` writes `say <text>` for a line of speech and `end` when its turn is over, and answers every line it is sent. `fakeagent adapter` reads that and writes the conversation form (`conversation-format.md`): a turn of the role `agent` for each turn it writes. osmo adds the person's replies as turns of the role `user`.

What the profile does not have is left out, and osmo shows less instead of failing:

| Missing key | What you see |
|---|---|
| `resume` | `osmo agent fakeagent <id>` says the profile has no resume words and starts nothing |
| `transcripts`, `format` | `latest` and `--follow fakeagent` say the profile has no transcripts; a new session needs neither |
| a mode, model and command list (this CLI has no `init` event) | the status row shows no mode or model; `P`, `O` and `H` say `no agent here`; Tab completes nothing, `@path` included |

A reply that starts with `/` is sent as typed, because without a list of commands osmo cannot tell it from any other reply.

## Native feel: completion, modes, model, interrupt

What the agent can do comes from its `init` event, which Claude Code sends with every turn: `slash_commands`, `skills`, `tools`, `permissionMode`, `model`, and `terminal_slash_commands` (commands that only work in its own terminal screen, such as `/doctor`). osmo keeps the newest and shows it:

- **Status row:** the permission mode and model, `acceptEdits · opus`, before the other messages. They change when the agent has agreed to a change, not when you ask, so the row is always what the agent is using.
- **Short reply, `I`:** a one-line prompt in the status row. Enter sends, Esc cancels, up and down recall earlier replies, Tab completes the word: a `/command` at the start of the reply from the agent's commands and skills, or an `@path` from the files of the folder osmo was started in (a file or folder whose name has a space is not offered, because the agent would read `@my file.txt` as the mention `@my` and a word). One candidate completes (a folder keeps the cursor inside it); several complete what they share and the status heading lists them. A longer reply is still `a`, which opens your editor; its header lists the commands (`osmo complete` does the same from inside the editor, see `complete.md`).
- **Reply in your editor, `a`:** opens `$VISUAL`, then `$EDITOR`, in tmux beside the reader and anywhere else over it (the conversation comes back when the editor closes). It never falls back to `vi`: with neither set the status row says `no editor found: set $VISUAL or $EDITOR, or use I to reply in place`, and it says the same kind of thing for an editor that is not on `PATH` or a window editor that returns at once (`code`, `subl` and the like need `--wait` or `-w`: `VISUAL="code --wait"`). An editor that exits with an error shows `editor exited with status N: reply not sent`. The session stays open in every case. ctrl-c typed in the editor stops the editor only: the agent runs in its own process group, so the terminal's interrupt does not reach it. The full keys help (`?`) says when `a` and `I` work.
- **Mode, `P`:** cycles `default`, `acceptEdits`, `plan` (`set_permission_mode`). `:mode plan` sets one; `:mode` alone shows it.
- **Model, `O`:** opens the command line on `model `; type a name and Enter (`set_model`). `:model haiku` does the same; `:model` alone shows it. A refused change leaves the status row as it was and says why.
- **Interrupt, `H`:** the same as a reply that starts with `!` and has nothing after it: an open request is denied, the partial text gets `[interrupted]`, the agent's turn ends with an error result. `:interrupt` is the same. With nothing running it says so.
- The keys are in every preset (`lefty` has `F`, `ctrl+g`, `ctrl+r` and `ctrl+e` in their places) and can be rebound with the actions `reply_inline`, `cycle_mode`, `set_model` and `interrupt`. Without an agent that reports its modes and model (a file, a pipe, `--lines`, or a profile without `stream-json`) they say `no agent here`.

### What is sent as typed

A reply that starts with `/command` or mentions `@file` goes to the agent as it is: Claude Code expands both itself. `/compact` is sent like any other command. osmo refuses, and sends nothing, a reply whose first word is one of the agent's `terminal_slash_commands`: the reply key says `/doctor only works in the interactive Claude Code`.

Shell lines (`!ls` in the interactive screen) are not supported: a reply that starts with `!` means interrupt in osmo (see `stream-json.md`).

### Permission suggestions

When the agent offers `permission_suggestions` with a request, the permission turn lists them:

```
Allow? Reply y or n, or a number:
1: accept edits for the session
```

`y` and `n` work as before; a number allows and sends that suggestion back as `updatedPermissions` (accept edits for the session, always allow a rule in this project, and so on). A suggestion osmo does not know is listed as `apply suggestion (<type>)` and sent back untouched.

### Checked, and not

Checked against `claude` 2.1.332: the content of `init` including `terminal_slash_commands`; `can_use_tool` with a `setMode` suggestion; allowing with `updatedInput`; `set_permission_mode` (with `acceptEdits`) and `set_model` answered `success`, `set_model` with the full model name in its answer (osmo shows that name); `interrupt` answered `success` and the turn ending with an `error_during_execution` result with the partial text kept; `/skill` and `@file` expanded by the agent; `--resume`.

**Not checked against a live agent** (the tests use scripted children written to these shapes): the `plan` mode, an `error` answer to a control request, deny answers, `updatedPermissions` in an allow answer, suggestion types other than `setMode`, `AskUserQuestion`, `/compact`, `@` paths outside the folder, resuming from another folder.
