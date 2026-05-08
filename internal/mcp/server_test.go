package mcp_test

import (
	"context"
	"testing"

	mcpsdk "github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/BRO3886/ical/internal/calclient"
	icalmcp "github.com/BRO3886/ical/internal/mcp"
)

// newTestPair starts the ical MCP server connected to an in-memory test
// client. The returned cleanup func tears both sessions down.
func newTestPair(t *testing.T, opts icalmcp.Options) (*mcpsdk.ClientSession, *calclient.FakeClient, func()) {
	t.Helper()
	cal := calclient.NewFakeClient()
	opts.Client = cal

	server, err := icalmcp.NewServer(opts)
	if err != nil {
		t.Fatalf("NewServer: %v", err)
	}

	t1, t2 := mcpsdk.NewInMemoryTransports()
	ctx := context.Background()

	srvSession, err := server.SDK().Connect(ctx, t1, nil)
	if err != nil {
		t.Fatalf("server.Connect: %v", err)
	}

	client := mcpsdk.NewClient(&mcpsdk.Implementation{Name: "test", Version: "0.0.1"}, nil)
	clientSession, err := client.Connect(ctx, t2, nil)
	if err != nil {
		t.Fatalf("client.Connect: %v", err)
	}

	cleanup := func() {
		_ = clientSession.Close()
		_ = srvSession.Wait()
	}
	return clientSession, cal, cleanup
}

func TestServer_ListTools_Empty(t *testing.T) {
	client, _, cleanup := newTestPair(t, icalmcp.Options{})
	defer cleanup()

	res, err := client.ListTools(context.Background(), nil)
	if err != nil {
		t.Fatalf("ListTools: %v", err)
	}
	if got := len(res.Tools); got != 0 {
		t.Errorf("expected 0 tools registered, got %d", got)
	}
}
