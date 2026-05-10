package commands

import (
	"bytes"
	"encoding/json"
	"strings"
	"testing"
)

func TestPrintMCPConfig_ContainsExecutablePathAndArgs(t *testing.T) {
	var buf bytes.Buffer
	if err := printMCPConfig(&buf); err != nil {
		t.Fatalf("printMCPConfig: %v", err)
	}

	var got map[string]any
	if err := json.Unmarshal(buf.Bytes(), &got); err != nil {
		t.Fatalf("output is not valid JSON: %v\n--- output ---\n%s", err, buf.String())
	}

	servers, ok := got["mcpServers"].(map[string]any)
	if !ok {
		t.Fatalf("missing mcpServers map: %v", got)
	}
	ical, ok := servers["ical"].(map[string]any)
	if !ok {
		t.Fatalf("missing ical entry: %v", servers)
	}
	if _, ok := ical["command"].(string); !ok {
		t.Errorf("missing command string: %v", ical)
	}
	args, ok := ical["args"].([]any)
	if !ok || len(args) != 1 || args[0] != "mcp" {
		t.Errorf("expected args=[\"mcp\"], got %v", ical["args"])
	}
	if !strings.Contains(buf.String(), "\n") {
		t.Errorf("expected pretty-printed JSON with newlines")
	}
}
