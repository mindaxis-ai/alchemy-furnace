package agentmcp

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/modelcontextprotocol/go-sdk/mcp"
)

func TestDiscoverToolsThroughStreamableHTTP(t *testing.T) {
	server := mcp.NewServer(&mcp.Implementation{Name: "fixture", Version: "1"}, nil)
	server.AddTool(&mcp.Tool{Name: "sample", InputSchema: map[string]any{"type": "object"}},
		func(context.Context, *mcp.CallToolRequest) (*mcp.CallToolResult, error) {
			return &mcp.CallToolResult{Content: []mcp.Content{&mcp.TextContent{Text: "sample result"}}}, nil
		})
	httpServer := httptest.NewServer(mcp.NewStreamableHTTPHandler(func(*http.Request) *mcp.Server {
		return server
	}, nil))
	defer httpServer.Close()

	tools, err := Discover(context.Background(), httpServer.URL, "")
	if err != nil || len(tools) != 1 || tools[0].Name != "sample" {
		t.Fatalf("tools = %#v, err = %v", tools, err)
	}
	output, err := Call(context.Background(), httpServer.URL, "", "sample", map[string]any{})
	if err != nil || output != "sample result" {
		t.Fatalf("output = %q, err = %v", output, err)
	}
}
