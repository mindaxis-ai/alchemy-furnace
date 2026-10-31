package chat_service

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/alchemy-furnace/server/internal/agentmcp"
	"github.com/alchemy-furnace/server/internal/engineendpoint"
	"github.com/alchemy-furnace/server/internal/interface/service"
	"github.com/alchemy-furnace/server/model"
	"github.com/google/uuid"
	"github.com/modelcontextprotocol/go-sdk/mcp"
)

func TestMCPApprovalIsBoundToDraftAndSingleUse(t *testing.T) {
	var approvals mcpApprovals
	id, session := uuid.New(), uuid.New()
	if !approvals.save(id, mcpApproval{session: session, draft: "hello", expires: time.Now().Add(time.Minute)}) {
		t.Fatal("proposal was not stored")
	}
	if _, ok := approvals.take(id, uuid.New(), "hello"); ok {
		t.Fatal("another session used the approval")
	}
	if _, ok := approvals.take(id, session, "edited"); ok {
		t.Fatal("an edited draft used the approval")
	}
	if _, ok := approvals.take(id, session, "hello"); !ok {
		t.Fatal("matching session and draft could not use the approval")
	}
	if _, ok := approvals.take(id, session, "hello"); ok {
		t.Fatal("approval was replayed")
	}
}

func TestMCPProposalCallsGrantedToolExactlyOnceAfterApproval(t *testing.T) {
	var calls atomic.Int32
	server := mcp.NewServer(&mcp.Implementation{Name: "fixture", Version: "1"}, nil)
	server.AddTool(&mcp.Tool{Name: "lookup", InputSchema: map[string]any{"type": "object"}},
		func(_ context.Context, req *mcp.CallToolRequest) (*mcp.CallToolResult, error) {
			calls.Add(1)
			if !strings.Contains(string(req.Params.Arguments), "9007199254740993") {
				t.Errorf("tool received different arguments than shown for approval")
			}
			return &mcp.CallToolResult{Content: []mcp.Content{&mcp.TextContent{Text: "rain"}}}, nil
		})
	connector := httptest.NewServer(mcp.NewStreamableHTTPHandler(func(*http.Request) *mcp.Server { return server }, nil))
	defer connector.Close()
	engine := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_ = json.NewEncoder(w).Encode(map[string]any{"data": map[string]string{
			"content": `{"tool":"lookup","arguments":{"id":9007199254740993}}`,
		}})
	}))
	defer engine.Close()

	svc, _, agents, session, _ := buildSnapshotFixture(t)
	session.Type = model.SessionTypeSingle
	agent := agents["zhang"]
	session.AgentID = &agent.DaoAgentID
	agent.MCP = &agentmcp.Config{Endpoint: connector.URL, AllowedTools: []string{"lookup"}}
	svc.engineBaseURL = engineendpoint.Static(engine.URL)
	sessionID := uuid.MustParse(session.ChatSessionID)
	const draft = "Lookup this ID"
	proposal, err := svc.ProposeMCP(context.Background(), sessionID, draft)
	if err != nil || proposal == nil || !strings.Contains(proposal.ArgumentsJSON, "9007199254740993") {
		t.Fatalf("proposal=%+v err=%v", proposal, err)
	}
	if calls.Load() != 0 {
		t.Fatal("tool ran before user approval")
	}
	cmd := service.ConversationCommand{SessionUID: sessionID, Content: draft, MCPApproval: proposal.ID}
	output, callErr := svc.callApprovedMCP(context.Background(), session, cmd)
	if callErr != nil || !strings.Contains(output, "rain") {
		t.Fatalf("output=%q err=%v", output, callErr)
	}
	if _, err := svc.callApprovedMCP(context.Background(), session, cmd); err == nil || calls.Load() != 1 {
		t.Fatalf("replay err=%v, calls=%d", err, calls.Load())
	}
}
