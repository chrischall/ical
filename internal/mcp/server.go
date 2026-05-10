// Package mcp implements ical's MCP server. It exposes the calendar tool
// surface (read, write, calendar CRUD, import/export) over the Model Context
// Protocol, transported via stdio so MCP-aware clients (Claude Desktop, etc.)
// can drive macOS Calendar through the same engine the CLI uses.
package mcp

import (
	"context"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"os"
	"strings"

	mcpsdk "github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/BRO3886/ical/internal/calclient"
)

// Options configures a Server.
type Options struct {
	// Client is the calendar client tool handlers call. Required.
	Client calclient.Client
	// Version is the version string surfaced to clients via the MCP
	// `initialize` response. Defaults to "dev".
	Version string
	// ReadOnly suppresses every tool that mutates state.
	ReadOnly bool
	// Logger receives diagnostic logs. Defaults to a stderr JSON handler.
	Logger *slog.Logger
}

// Server wraps an mcpsdk.Server with ical-specific tool registration.
type Server struct {
	sdk  *mcpsdk.Server
	cal  calclient.Client
	log  *slog.Logger
	opts Options
}

// NewServer constructs a Server with all tools registered. Returns an error
// if Options.Client is nil.
func NewServer(opts Options) (*Server, error) {
	if opts.Client == nil {
		return nil, errors.New("calclient.Client is required")
	}
	if opts.Version == "" {
		opts.Version = "dev"
	}
	if opts.Logger == nil {
		opts.Logger = slog.New(slog.NewJSONHandler(os.Stderr, nil))
	}

	sdk := mcpsdk.NewServer(&mcpsdk.Implementation{
		Name:    "ical",
		Version: opts.Version,
		Title:   "macOS Calendar",
	}, nil)

	s := &Server{sdk: sdk, cal: opts.Client, log: opts.Logger, opts: opts}
	s.registerTools()
	return s, nil
}

// SDK exposes the underlying *mcpsdk.Server for tests that need direct access
// (e.g., Connect with an in-memory transport).
func (s *Server) SDK() *mcpsdk.Server { return s.sdk }

// Run starts the stdio transport and blocks until ctx is canceled or stdin
// closes. The MCP SDK reads from os.Stdin and writes to os.Stdout, so callers
// must redirect any other stdout writes elsewhere before calling Run.
//
// A clean stdin-close (io.EOF, ErrConnectionClosed, or the SDK's internal
// "server is closing: EOF" sentinel) is treated as a normal exit and returns nil.
func (s *Server) Run(ctx context.Context) error {
	err := s.sdk.Run(ctx, &mcpsdk.StdioTransport{})
	if err == nil {
		return nil
	}
	// Stdin closed cleanly — not an error.
	if errors.Is(err, io.EOF) || errors.Is(err, mcpsdk.ErrConnectionClosed) {
		return nil
	}
	// The jsonrpc2 layer wraps a clean stdin-close as "server is closing: EOF"
	// using fmt.Errorf("%w: %v", ErrServerClosing, writeErr) where writeErr is
	// io.EOF. Since ErrServerClosing is internal to the SDK, we detect it by
	// checking that the error message ends with ": EOF".
	if strings.HasSuffix(err.Error(), ": EOF") {
		return nil
	}
	return err
}

// registerTools is the single point that wires every tool. It is split per
// category in tools_*.go files. Right now it does nothing; later tasks add
// concrete tool registrations.
func (s *Server) registerTools() {
	// Read tools (always registered).
	s.registerEventReadTools()
	s.registerCalendarReadTools()
	if s.opts.ReadOnly {
		return
	}
	// Write tools.
	s.registerEventWriteTools()
	s.registerCalendarWriteTools()
	s.registerImportTools()
}

// okResult builds a successful CallToolResult and returns the typed output.
// The SDK auto-mirrors Out into both StructuredContent and a TextContent
// JSON block, so the result itself only needs to be non-nil-and-empty.
func okResult[Out any](out Out) (*mcpsdk.CallToolResult, Out, error) {
	return &mcpsdk.CallToolResult{}, out, nil
}

// errResult is a thin helper for handlers that want to surface a typed
// failure. The SDK turns the returned error into a CallToolResult with
// IsError: true and the message as the only content. The code prefix
// (e.g., "invalid_args", "upstream", "not_found") gives the LLM a
// stable handle on the failure mode.
func errResult[Out any](code, msg string) (*mcpsdk.CallToolResult, Out, error) {
	var zero Out
	return nil, zero, fmt.Errorf("%s: %s", code, msg)
}
