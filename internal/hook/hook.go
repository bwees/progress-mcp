package hook

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"time"
)

const (
	// QuickLimit is the time that a command can run before the agent gets the reminder.
	QuickLimit = 30 * time.Second

	preToolUse = "PreToolUse"
	shellTool  = "Bash"
	waitTool   = "t3_background_wait"

	reminder = `If %s takes more than one minute in total and has no progress bar, call progress_start now, before you wait more or end your turn.
If no log file shows a count, count the finished parts (steps, packages, files). Send the count to hookUrl from a background loop, or after each poll.
Do not do this for a server or for a job that has a bar.`
)

type event struct {
	Name      string `json:"hook_event_name"`
	Tool      string `json:"tool_name"`
	ToolUseID string `json:"tool_use_id"`
	ToolInput struct {
		Command string `json:"command"`
		Waiting *bool  `json:"waiting"`
	} `json:"tool_input"`
	AntigravityCall *antigravityCall `json:"toolCall"`
	Result          string           `json:"result"`
	Error           string           `json:"error"`
}

type antigravityCall struct {
	Args struct {
		ToolName  string
		Arguments struct {
			Waiting *bool `json:"waiting"`
		}
	} `json:"args"`
}

type Hook struct {
	Dir        string
	QuickLimit time.Duration
}

// Run reads one event of Claude Code, Codex or Antigravity and reminds the agent to show a progress bar.
//
// Claude Code calls a tool when it starts to wait, so its hook replies to that call.
// Codex polls a command without an event. Its hook runs in the background from the start
// of the command, and replies only if the command does not end in the quick limit.
// Antigravity has one tool name for all MCP calls, and its hook can only replace the result.
func (h Hook) Run(input io.Reader, output io.Writer) error {
	var e event
	if err := json.NewDecoder(input).Decode(&e); err != nil {
		return fmt.Errorf("decode the hook event: %w", err)
	}
	switch {
	case e.AntigravityCall != nil:
		args := e.AntigravityCall.Args
		if args.ToolName != waitTool || e.Error != "" || stopsWait(args.Arguments.Waiting) {
			return nil
		}
		return json.NewEncoder(output).Encode(map[string]string{
			"overwriteResult": e.Result + "\n\n" + fmt.Sprintf(reminder, "this job"),
		})
	case e.Tool == shellTool && e.Name == preToolUse:
		time.Sleep(h.QuickLimit)
		err := os.Remove(h.endMark(e))
		if !errors.Is(err, fs.ErrNotExist) {
			return err
		}
		firstLine, _, _ := strings.Cut(e.ToolInput.Command, "\n")
		return remind(output, e, fmt.Sprintf("the command `%s`", firstLine))
	case e.Tool == shellTool:
		return os.WriteFile(h.endMark(e), nil, 0o600)
	case stopsWait(e.ToolInput.Waiting):
		return nil
	}
	return remind(output, e, "this job")
}

func stopsWait(waiting *bool) bool {
	return waiting != nil && !*waiting
}

func (h Hook) endMark(e event) string {
	return filepath.Join(h.Dir, "progress-mcp-ended-"+filepath.Base(e.ToolUseID))
}

func remind(output io.Writer, e event, job string) error {
	return json.NewEncoder(output).Encode(map[string]any{"hookSpecificOutput": map[string]string{
		"hookEventName":     e.Name,
		"additionalContext": fmt.Sprintf(reminder, job),
	}})
}
