package server

import (
	"bufio"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/bwees/progress-mcp/internal/progress"
	"github.com/modelcontextprotocol/go-sdk/mcp"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestAgentStartsAJobAndTheCardFollowsIt(t *testing.T) {
	store, err := progress.NewStore(t.TempDir())
	require.NoError(t, err)
	service := progress.NewService(store)
	defer service.Close()

	view := httptest.NewServer(ViewHandler(Config{}, service).Mux)
	defer view.Close()
	agent := httptest.NewUnstartedServer(nil)
	cfg := Config{AgentAddr: agent.Listener.Addr().String(), ViewURL: view.URL}
	agent.Config.Handler = AgentHandler(cfg, service).Mux
	agent.Start()
	defer agent.Close()

	client := mcp.NewClient(&mcp.Implementation{Name: "test"}, nil)
	session, err := client.Connect(t.Context(), &mcp.StreamableClientTransport{
		Endpoint: agent.URL + "/mcp", DisableStandaloneSSE: true,
	}, nil)
	require.NoError(t, err)
	defer func() { _ = session.Close() }()

	log := filepath.Join(t.TempDir(), "secret-name.log")
	require.NoError(t, os.WriteFile(log, []byte("1/2 tests\n"), 0o600))
	call := func(tool string, arguments map[string]any, out any) {
		t.Helper()
		result, err := session.CallTool(t.Context(), &mcp.CallToolParams{Name: tool, Arguments: arguments})
		require.NoError(t, err)
		require.False(t, result.IsError)
		data, err := json.Marshal(result.StructuredContent)
		require.NoError(t, err)
		require.NoError(t, json.Unmarshal(data, out))
	}
	var started StartOutput
	call("progress_start", map[string]any{"title": "tests", "logPath": log, "format": "{done}/{total} tests"}, &started)

	response, err := http.Get(started.StreamURL)
	require.NoError(t, err)
	defer func() { _ = response.Body.Close() }()
	assert.Equal(t, "*", response.Header.Get("Access-Control-Allow-Origin"))
	events := bufio.NewScanner(response.Body)
	waitFor := func(done func(progress.Snapshot) bool) {
		t.Helper()
		for events.Scan() {
			assert.NotContains(t, events.Text(), "secret-name")
			data, ok := strings.CutPrefix(events.Text(), "data: ")
			if !ok {
				continue
			}
			var job progress.Snapshot
			require.NoError(t, json.Unmarshal([]byte(data), &job))
			if done(job) {
				return
			}
		}
		t.Fatal("the stream ended")
	}
	waitFor(func(job progress.Snapshot) bool { return job.Done == 1 && job.Total == 2 })

	post := func(url, body string) int {
		t.Helper()
		response, err := http.Post(url, "application/json", strings.NewReader(body))
		require.NoError(t, err)
		require.NoError(t, response.Body.Close())
		return response.StatusCode
	}
	assert.Equal(t, http.StatusOK, post(started.HookURL, `{"lastLine":"from the hook"}`))
	assert.Equal(t, http.StatusBadRequest, post(started.HookURL, `{"state":"unknown"}`))
	assert.Equal(t, http.StatusNotFound, post(started.HookURL+"x", `{"done":1}`))

	var finished progress.Snapshot
	call("progress_finish", map[string]any{"id": started.Job.ID, "state": "failed"}, &finished)
	waitFor(func(job progress.Snapshot) bool { return job.State == progress.StateFailed })
}
