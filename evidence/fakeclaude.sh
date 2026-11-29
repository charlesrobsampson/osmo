#!/bin/sh
# stand-in for claude -p stream-json: asks permission for a command, then answers
read -r first
printf '%s\n' '{"type":"stream_event","event":{"type":"message_start","message":{"id":"m1"}}}'
printf '%s\n' '{"type":"stream_event","event":{"type":"content_block_delta","delta":{"type":"text_delta","text":"I will list the files.\n"}}}'
printf '%s\n' '{"type":"assistant","message":{"id":"m1","content":[{"type":"tool_use","id":"tu1","name":"Bash","input":{"command":"ls -la","description":"list"}}]}}'
printf '%s\n' '{"type":"control_request","request_id":"r1","request":{"subtype":"can_use_tool","tool_name":"Bash","tool_use_id":"tu1","input":{"command":"ls -la"}}}'
read -r answer
echo "$answer" >> "$FAKE_LOG"
printf '%s\n' '{"type":"user","message":{"role":"user","content":[{"type":"tool_result","tool_use_id":"tu1","content":"total 0","is_error":false}]}}'
printf '%s\n' '{"type":"stream_event","event":{"type":"content_block_delta","delta":{"type":"text_delta","text":"The folder is empty.\n"}}}'
printf '%s\n' '{"type":"future_event","x":1}'
printf '%s\n' '{"type":"result","subtype":"success","is_error":false,"duration_ms":2100,"total_cost_usd":0.0042,"stop_reason":"end_turn","permission_denials":[]}'
read -r more
