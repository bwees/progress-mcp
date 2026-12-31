package hook

import (
	"bytes"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"
)

const (
	commandStart    = `{"hook_event_name":"PreToolUse","tool_name":"Bash","tool_use_id":"exec-1","tool_input":{"command":"go test ./..."}}`
	antigravityWait = `{"hookEventName":"PostToolUse","toolCall":{"name":"call_mcp_tool","args":{"ServerName":"t3-code","ToolName":"t3_background_wait","Arguments":{"taskIds":["a"]}}},"result":"wait result"}`
	commandEnd      = `{"hook_event_name":"PostToolUse","tool_name":"Bash","tool_use_id":"exec-1","tool_input":{"command":"go test ./..."}}`
)

func TestRun(t *testing.T) {
	tests := map[string]struct {
		events []string
		want   string
	}{
		"the agent waits":                    {[]string{`{"hook_event_name":"PostToolUse","tool_name":"mcp__t3-code__t3_background_wait","tool_input":{"taskIds":["a"]}}`}, "If this job"},
		"the agent stops the wait":           {[]string{`{"hook_event_name":"PostToolUse","tool_name":"mcp__t3-code__t3_background_wait","tool_input":{"taskIds":["a"],"waiting":false}}`}, ""},
		"the command still runs":             {[]string{commandStart}, "go test ./..."},
		"the command ended quickly":          {[]string{commandEnd, commandStart}, ""},
		"Antigravity waits":                  {[]string{antigravityWait}, `wait result\n\nIf this job`},
		"Antigravity stops the wait":         {[]string{`{"toolCall":{"args":{"ToolName":"t3_background_wait","Arguments":{"waiting":false}}}}`}, ""},
		"Antigravity cannot wait":            {[]string{`{"toolCall":{"args":{"ToolName":"t3_background_wait"}},"error":"failed"}`}, ""},
		"Antigravity calls a different tool": {[]string{`{"toolCall":{"args":{"ToolName":"device_list"}}}`}, ""},
	}
	for name, test := range tests {
		t.Run(name, func(t *testing.T) {
			var output bytes.Buffer
			hook := Hook{Dir: t.TempDir()}
			for _, event := range test.events {
				require.NoError(t, hook.Run(strings.NewReader(event), &output))
			}
			if test.want == "" {
				require.Empty(t, output.String())
				return
			}
			require.Contains(t, output.String(), test.want)
		})
	}
}
