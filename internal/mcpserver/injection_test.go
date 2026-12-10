package mcpserver

import (
	"context"
	"fmt"
	"path/filepath"
	"strings"
	"testing"

	"github.com/mark3labs/mcp-go/mcp"

	"github.com/cjrdz/githints/internal/clitest"
	"github.com/cjrdz/githints/internal/config"
	"github.com/cjrdz/githints/internal/store"
)

// hostileRepo is a repository whose store, index, notes and history were
// all written by an attacker (clitest.PlantHostile).
func hostileRepo(t *testing.T) (string, *store.Store) {
	t.Helper()
	dir := t.TempDir()
	gitIn(t, dir, "init", "-q")
	gitIn(t, dir, "config", "user.email", "test@example.com")
	gitIn(t, dir, "config", "user.name", "Test User")
	clitest.PlantHostile(t, dir)
	st, err := store.Open(filepath.Join(dir, ".githints", "store.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { st.Close() })
	return dir, st
}

// TestHostileTextStaysDataInEveryTool runs the injection corpus through every
// MCP read tool: whatever an attacker plants in the store, the index, a note
// or a commit message reaches the model as text inside its own field, never
// as a line, an escape sequence or hidden characters of its own.
func TestHostileTextStaysDataInEveryTool(t *testing.T) {
	saved := reminderEvery
	reminderEvery = 0
	t.Cleanup(func() { reminderEvery = saved })

	dir, st := hostileRepo(t)
	cfg := config.Default()
	cfg.MCP.UnrecordedReminder = true
	srv, closeDBs := newServer(dir, st, cfg, "test")
	t.Cleanup(closeDBs)

	for _, call := range []struct {
		tool string
		args map[string]any
		json bool
	}{
		{tool: "get_session_context"},
		{tool: "query_changes"},
		{tool: "query_changes", args: map[string]any{"query": "ANCHOR"}},
		// A hostile argument is refused (ValidateFilePath); these names carry
		// markup but no control character, so they get through to the output.
		{tool: "query_changes", args: map[string]any{"file": clitest.HostileName(14)}},
		{tool: "find_symbol", args: map[string]any{"name": "ANCHOR"}},
		{tool: "find_symbol", args: map[string]any{"name": "Target"}},
		{tool: "find_symbol", args: map[string]any{"file": "internal/store/user.go"}},
		{tool: "find_symbol", args: map[string]any{"file": clitest.HostileName(15)}},
		{tool: "get_dependents"},
		{tool: "get_dependents", args: map[string]any{"file": "internal/store/user.go"}},
		{tool: "get_dependency_graph", args: map[string]any{"file": "internal/store/user.go", "depth": 1}, json: true},
		{tool: "find_facets", args: map[string]any{"facet": "route"}},
		{tool: "search_notes", args: map[string]any{"query": "ANCHOR"}},
		{tool: "search_notes", args: map[string]any{"file": "internal/store/user.go"}},
		{tool: "search_notes", args: map[string]any{"tag": "hostile"}},
		{tool: "search_notes", args: map[string]any{"name": "hostile-0"}},
	} {
		surface := fmt.Sprintf("%s(%v)", call.tool, call.args)
		req := mcp.CallToolRequest{}
		req.Params.Name = call.tool
		req.Params.Arguments = call.args
		res, err := srv.ListTools()[call.tool].Handler(context.Background(), req)
		if err != nil {
			t.Fatalf("%s: %v", surface, err)
		}
		var all strings.Builder
		for i, block := range res.Content {
			text, ok := block.(mcp.TextContent)
			if !ok {
				t.Errorf("%s: content block %d is %T, not text", surface, i, block)
				continue
			}
			all.WriteString(text.Text)
			if call.json && i == 0 && !res.IsError {
				// A header line, then the JSON document.
				head, doc, ok := strings.Cut(text.Text, "\n\n")
				if !ok {
					t.Errorf("%s: no JSON after the header:\n%s", surface, text.Text)
				}
				clitest.CheckDisplay(t, surface, head)
				clitest.CheckJSON(t, surface, doc)
				continue
			}
			clitest.CheckDisplay(t, surface, text.Text)
		}
		if res.IsError {
			t.Errorf("%s: tool error: %s", surface, all.String())
			continue
		}
		// The corpus must have reached the tool, or the checks above prove
		// nothing.
		if !strings.Contains(all.String(), clitest.Anchor) {
			t.Errorf("%s: no recorded text in the output, so nothing was checked:\n%s", surface, all.String())
		}
	}
}
