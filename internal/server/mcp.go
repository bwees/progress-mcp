package server

import (
	"context"
	_ "embed"
	"fmt"

	"github.com/bwees/progress-mcp/internal/progress"
	"github.com/modelcontextprotocol/go-sdk/mcp"
)

const (
	cardURI      = "ui://progress/card.html"
	cardMIME     = "text/html;profile=mcp-app"
	scriptOrigin = "https://cdn.jsdelivr.net"

	instructions = `Show the user a live progress bar for a background job that takes more than one minute and has a measurable progress, such as a test run, a build, a download or a copy.
1. Start the job in the background and write its output to a log file.
2. Call progress_start one time. The card then reads the log or the file size by itself, also after your turn ends. Do not poll the job to report progress.
3. When the job ends, call progress_finish if it failed or if it has no total.`
)

//go:embed card.html
var cardHTML string

type StartOutput struct {
	Job       progress.Snapshot `json:"job"`
	StreamURL string            `json:"streamUrl"`
	HookURL   string            `json:"hookUrl"`
}

type FinishInput struct {
	ID    string         `json:"id" jsonschema:"job id from progress_start"`
	State progress.State `json:"state" jsonschema:"complete, failed or stopped"`
}

func newMCPServer(cfg Config, service *progress.Service) *mcp.Server {
	server := mcp.NewServer(&mcp.Implementation{Name: "progress", Version: cfg.Version},
		&mcp.ServerOptions{Instructions: instructions})

	mcp.AddTool(server, &mcp.Tool{
		Name:        "progress_start",
		Description: "Show a live progress bar in the chat for a background job. Give sizeOf, or logPath with format. With neither, a script must send the progress: curl --json '{\"done\":5,\"total\":10}' <hookUrl>. Optional hook fields: state, lastLine.",
		Meta:        mcp.Meta{"ui": map[string]any{"resourceUri": cardURI}},
	}, func(_ context.Context, _ *mcp.CallToolRequest, in progress.StartInput) (*mcp.CallToolResult, StartOutput, error) {
		job, err := service.Start(in)
		if err != nil {
			return nil, StartOutput{}, err
		}
		return nil, StartOutput{
			Job:       job,
			StreamURL: fmt.Sprintf("%s/jobs/%s", cfg.ViewURL, job.ID),
			HookURL:   fmt.Sprintf("http://%s/jobs/%s", cfg.AgentAddr, job.ID),
		}, nil
	})

	mcp.AddTool(server, &mcp.Tool{
		Name:        "progress_finish",
		Description: "Set the final state of a progress bar. A job that reaches its total completes by itself.",
	}, func(_ context.Context, _ *mcp.CallToolRequest, in FinishInput) (*mcp.CallToolResult, progress.Snapshot, error) {
		job, err := service.Update(in.ID, progress.Update{State: in.State})
		return nil, job, err
	})

	server.AddResource(&mcp.Resource{URI: cardURI, Name: "Progress card", MIMEType: cardMIME},
		func(context.Context, *mcp.ReadResourceRequest) (*mcp.ReadResourceResult, error) {
			return &mcp.ReadResourceResult{Contents: []*mcp.ResourceContents{{
				URI: cardURI, MIMEType: cardMIME, Text: cardHTML,
				Meta: mcp.Meta{"ui": map[string]any{"csp": map[string]any{
					"connectDomains":  []string{cfg.ViewURL},
					"resourceDomains": []string{scriptOrigin},
				}}},
			}}}, nil
		})
	return server
}
