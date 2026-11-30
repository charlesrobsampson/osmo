#!/bin/sh
# stand-in for claude -p stream-json with the control requests of osmo agent:
# an init event per turn, mode and model changes, interrupt, and a permission
# request that comes with a suggestion. Every line it is sent goes to $FAKE_LOG.
mode=default
model=opus
init() {
  printf '%s\n' '{"type":"system","subtype":"init","session_id":"fake-1","model":"'"$model"'","permissionMode":"'"$mode"'","slash_commands":["compact","review","commit"],"skills":["pdf"],"tools":["Bash","Edit"],"capabilities":{},"terminal_slash_commands":["doctor","color"]}'
}
id_of() { printf '%s' "$1" | sed 's/.*"request_id":"\([^"]*\)".*/\1/'; }
init
while read -r line; do
  printf '%s\n' "$line" >> "$FAKE_LOG"
  case "$line" in
    *'"set_permission_mode"'*)
      mode=$(printf '%s' "$line" | sed 's/.*"mode":"\([^"]*\)".*/\1/')
      printf '%s\n' '{"type":"control_response","response":{"subtype":"success","request_id":"'"$(id_of "$line")"'","response":{}}}' ;;
    *'"set_model"'*)
      want=$(printf '%s' "$line" | sed 's/.*"model":"\([^"]*\)".*/\1/')
      case "$want" in
        nope) printf '%s\n' '{"type":"control_response","response":{"subtype":"error","request_id":"'"$(id_of "$line")"'","error":"unknown model"}}' ;;
        *) model=$want
           printf '%s\n' '{"type":"control_response","response":{"subtype":"success","request_id":"'"$(id_of "$line")"'","response":{}}}' ;;
      esac ;;
    *'"subtype":"interrupt"'*)
      printf '%s\n' '{"type":"control_response","response":{"subtype":"success","request_id":"'"$(id_of "$line")"'","response":{"still_queued":[]}}}'
      printf '%s\n' '{"type":"result","subtype":"error_during_execution","is_error":true,"duration_ms":10,"total_cost_usd":0,"stop_reason":"","permission_denials":[]}' ;;
    *'"type":"user"'*)
      init
      printf '%s\n' '{"type":"stream_event","event":{"type":"content_block_delta","delta":{"type":"text_delta","text":"Let me edit a file.\n"}}}'
      printf '%s\n' '{"type":"control_request","request_id":"r1","request":{"subtype":"can_use_tool","tool_name":"Edit","tool_use_id":"tu1","input":{"file_path":"a.go"},"permission_suggestions":[{"type":"setMode","mode":"acceptEdits","destination":"session"}]}}'
      read -r answer
      printf '%s\n' "$answer" >> "$FAKE_LOG"
      printf '%s\n' '{"type":"stream_event","event":{"type":"content_block_delta","delta":{"type":"text_delta","text":"Done.\n"}}}'
      printf '%s\n' '{"type":"result","subtype":"success","is_error":false,"duration_ms":900,"total_cost_usd":0.001,"stop_reason":"end_turn","permission_denials":[]}' ;;
  esac
done
