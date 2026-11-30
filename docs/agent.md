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
