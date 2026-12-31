# progress-mcp

`progress-mcp` shows a live progress bar in the chat for the background job of an AI agent. It is an MCP server with a card for hosts that support MCP Apps, such as T3 Code.

The agent calls `progress_start` one time. The server then reads the progress by itself, so the bar also moves after the turn ends and uses no tokens.

| Tool | Use |
| --- | --- |
| `progress_start` | Shows the card |
| `progress_finish` | Sets the final state: `complete`, `failed` or `stopped` |

| Source | Arguments of `progress_start` |
| --- | --- |
| Log file | `logPath`, and `format`, such as `processed {done}/{total} files` |
| File size | `sizeOf`, `total` in bytes, and `unit: bytes` |
| Script | None. Send updates to the `hookUrl` from the result |

```sh
curl --json '{"done": 5, "total": 10, "lastLine": "step 5"}' "$HOOK_URL"
```

Without a total, the bar shows only that the job runs. A job that does not change for 24 hours stops. The server deletes a job 30 days after its last change.

## NixOS

```nix
{
  imports = [ inputs.progress-mcp.nixosModules.default ];

  services.progress-mcp = {
    enable = true;
    user = "me";
    viewUrl = "https://machine.tailnet.ts.net:8446";
  };
}
```

Then add `http://127.0.0.1:8790/mcp` to the MCP servers of the agent.

| Port | Access |
| --- | --- |
| 8790 | MCP and hooks. Keep it on the loopback address, because its tools can read the log files of the user |
| 8791 | Card streams. Browsers must reach it at `viewUrl`. On a different device this needs HTTPS, for example `tailscale serve --bg --https=8446 http://127.0.0.1:8791` |

A card stream needs no login. The random job id in its address is the only protection, and the stream includes the last line of the log.

## Agent hook

`progress-mcp hook` reminds Claude Code, Codex and Antigravity to show a progress bar. The NixOS module puts the command on the PATH. The commands below do nothing on a machine that does not have it.

In T3 Code, Claude calls `t3_background_wait` when it starts to wait. Add this to `~/.claude/settings.json`:

```json
{
  "hooks": {
    "PostToolUse": [
      {
        "matcher": "mcp__t3-code__t3_background_wait",
        "hooks": [{ "type": "command", "command": "if command -v progress-mcp >/dev/null; then progress-mcp hook; fi" }]
      }
    ]
  }
}
```

Codex has no event for a wait. Its hook starts with each command, and gives the reminder if the command runs for more than 30 seconds. Write this to `/etc/codex/hooks.json`:

```json
{
  "hooks": {
    "PreToolUse": [
      {
        "matcher": "Bash",
        "hooks": [{ "type": "command", "async": true, "command": "if command -v progress-mcp >/dev/null; then progress-mcp hook; fi" }]
      }
    ],
    "PostToolUse": [
      {
        "matcher": "Bash",
        "hooks": [{ "type": "command", "command": "if command -v progress-mcp >/dev/null; then progress-mcp hook; fi" }]
      }
    ]
  }
}
```

Antigravity also calls `t3_background_wait`, but it has one tool name for all MCP calls. The hook ignores the other tools. Write this to `~/.gemini/config/hooks.json`:

```json
{
  "progress": {
    "PostToolUse": [
      {
        "matcher": "call_mcp_tool",
        "hooks": [{ "type": "command", "command": "if command -v progress-mcp >/dev/null; then progress-mcp hook; fi" }]
      }
    ]
  }
}
```

## Development

```sh
mise run dev
mise run lint
mise run test
```
