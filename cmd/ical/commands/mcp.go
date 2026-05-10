package commands

import (
	"context"
	"fmt"
	"io"
	"log/slog"
	"os"
	"os/signal"
	"syscall"

	"github.com/spf13/cobra"

	"github.com/BRO3886/ical/internal/calclient"
	icalmcp "github.com/BRO3886/ical/internal/mcp"
)

var (
	mcpReadOnly bool
	mcpLogFile  string
)

var mcpCmd = &cobra.Command{
	Use:   "mcp",
	Short: "Run an MCP server over stdio",
	Long: `Start a Model Context Protocol (MCP) server that exposes ical's
calendar tools to MCP-aware clients (Claude Desktop, Claude Code, Codex, etc.)
over stdio. The server runs until stdin closes or the parent process exits.`,
	RunE: func(cmd *cobra.Command, args []string) error {
		return runMCP(cmd.Context())
	},
}

func init() {
	mcpCmd.Flags().BoolVar(&mcpReadOnly, "read-only", false, "Disable tools that mutate state")
	mcpCmd.Flags().StringVar(&mcpLogFile, "log-file", "", "Append diagnostic logs to this path (default: stderr)")
	rootCmd.AddCommand(mcpCmd)
}

func runMCP(ctx context.Context) error {
	logger, closer, err := openMCPLogger(mcpLogFile)
	if err != nil {
		return err
	}
	if closer != nil {
		defer closer.Close()
	}

	cal, err := calclient.New()
	if err != nil {
		return fmt.Errorf("calendar access: %w", err)
	}

	server, err := icalmcp.NewServer(icalmcp.Options{
		Client:   cal,
		Version:  versionStr,
		ReadOnly: mcpReadOnly,
		Logger:   logger,
	})
	if err != nil {
		return err
	}

	ctx, stop := signal.NotifyContext(ctx, os.Interrupt, syscall.SIGTERM)
	defer stop()

	logger.Info("ical mcp server starting", "version", versionStr, "read_only", mcpReadOnly)
	if err := server.Run(ctx); err != nil {
		return err
	}
	return nil
}

func openMCPLogger(path string) (*slog.Logger, io.Closer, error) {
	if path == "" {
		return slog.New(slog.NewJSONHandler(os.Stderr, nil)), nil, nil
	}
	f, err := os.OpenFile(path, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0644)
	if err != nil {
		return nil, nil, fmt.Errorf("open log file: %w", err)
	}
	return slog.New(slog.NewJSONHandler(f, nil)), f, nil
}
