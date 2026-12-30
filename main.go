package main

import (
	"flag"
	"log"
	"os"

	"github.com/bwees/progress-mcp/internal/hook"
	"github.com/bwees/progress-mcp/internal/progress"
	"github.com/bwees/progress-mcp/internal/server"
	"go.uber.org/fx"
)

const hookCommand = "hook"

var version = "dev"

func main() {
	if len(os.Args) == 2 && os.Args[1] == hookCommand {
		reminder := hook.Hook{Dir: os.TempDir(), QuickLimit: hook.QuickLimit}
		if err := reminder.Run(os.Stdin, os.Stdout); err != nil {
			log.Fatal(err)
		}
		return
	}
	cfg := server.Config{Version: version}
	flag.StringVar(&cfg.AgentAddr, "agent-addr", "127.0.0.1:8790", "address for MCP and hooks")
	flag.StringVar(&cfg.ViewAddr, "view-addr", "127.0.0.1:8791", "address for the card streams")
	flag.StringVar(&cfg.ViewURL, "view-url", "http://127.0.0.1:8791", "origin that browsers use for the card streams")
	stateDir := flag.String("state-dir", os.Getenv("STATE_DIRECTORY"), "directory for the saved jobs")
	flag.Parse()
	if *stateDir == "" {
		flag.Usage()
		os.Exit(2)
	}

	fx.New(
		fx.NopLogger,
		fx.Supply(cfg),
		fx.Provide(func() (*progress.Store, error) { return progress.NewStore(*stateDir) }, progress.NewService),
		fx.Invoke(server.Serve),
	).Run()
}
