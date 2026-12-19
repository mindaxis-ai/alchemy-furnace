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

func TestSelectedSkillNarrowsMCPTools(t *testing.T) {
	agent := &model.DaoAgent{
		MCP:                 &agentmcp.Config{AllowedTools: []string{"lookup", "send"}},
		InstalledSkillNames: []string{"weekly-brief"},
		SkillMCPTools:       map[string][]string{"weekly-brief": {"lookup", "revoked"}},
	}
	for _, tt := range []struct {
		draft, tool string
		want        bool
	}{
		{"make a weekly brief", "lookup", true},
		{"make a weekly brief", "send", false},
		{"/skill weekly-brief run", "revoked", false},
		{"/skill unavailable run", "lookup", false},
		{"send a note", "send", true},
	} {
		if got := skillAllowsMCP(agent, tt.draft, tt.tool); got != tt.want {
			t.Errorf("%q, %q: allowed = %v, want %v", tt.draft, tt.tool, got, tt.want)
		}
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
	proposal, err := svc.ProposeMCP(context.Background(), sessionID, draft, false)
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

func TestMCPPlanEvaluatesTwoDependentStepsWithSeparateApproval(t *testing.T) {
	var calls atomic.Int32
	server := mcp.NewServer(&mcp.Implementation{Name: "eval", Version: "1"}, nil)
	for _, item := range []struct{ name, text string }{{"lookup", "fixture-item-42"}, {"inspect", "verified-result"}} {
		server.AddTool(&mcp.Tool{Name: item.name, InputSchema: map[string]any{"type": "object"}},
			func(_ context.Context, req *mcp.CallToolRequest) (*mcp.CallToolResult, error) {
				calls.Add(1)
				if item.name == "inspect" && !strings.Contains(string(req.Params.Arguments), "fixture-item-42") {
					t.Error("second action did not depend on the first result")
				}
				return &mcp.CallToolResult{Content: []mcp.Content{&mcp.TextContent{Text: item.text}}}, nil
			})
	}
	connector := httptest.NewServer(mcp.NewStreamableHTTPHandler(func(*http.Request) *mcp.Server { return server }, nil))
	defer connector.Close()
	engine := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var input struct{ Messages []map[string]string }
		_ = json.NewDecoder(r.Body).Decode(&input)
		choice := "null"
		if len(input.Messages) == 2 {
			switch text := input.Messages[1]["content"]; {
			case strings.Contains(text, "verified-result"):
			case strings.Contains(text, "fixture-item-42"):
				choice = `{"tool":"inspect","arguments":{"id":"fixture-item-42"}}`
			default:
				choice = `{"tool":"lookup","arguments":{}}`
			}
		}
		_ = json.NewEncoder(w).Encode(map[string]any{"data": map[string]string{"content": choice}})
	}))
	defer engine.Close()
	svc, _, agents, session, _ := buildSnapshotFixture(t)
	agent := agents["zhang"]
	session.Type, session.AgentID = model.SessionTypeSingle, &agent.DaoAgentID
	agent.MCP = &agentmcp.Config{Endpoint: connector.URL, AllowedTools: []string{"lookup", "inspect"}}
	svc.engineBaseURL = engineendpoint.Static(engine.URL)
	ctx, sessionID, draft := context.Background(), uuid.MustParse(session.ChatSessionID), "Look up and inspect the item"
	first, err := svc.ProposeMCP(ctx, sessionID, draft, false)
	if err != nil || first == nil || first.Tool != "lookup" || calls.Load() != 0 {
		t.Fatalf("initial proposal: %v, %v; calls=%d", first, err, calls.Load())
	}
	step, err := svc.AdvanceMCPPlan(ctx, sessionID, draft, first.ID)
	if err != nil || step.Next == nil || step.Next.Tool != "inspect" || calls.Load() != 1 {
		t.Fatalf("step one: %v, %v; calls=%d", step, err, calls.Load())
	}
	if _, err := svc.AdvanceMCPPlan(ctx, sessionID, draft, first.ID); err == nil || calls.Load() != 1 {
		t.Fatal("first approval was replayable")
	}
	// A saved result must not be sent to the model after revocation.
	agent.MCP.AllowedTools = []string{"inspect"}
	if _, err := svc.callApprovedMCP(ctx, session, service.ConversationCommand{SessionUID: sessionID, Content: draft, MCPApproval: step.Finish}); err == nil {
		t.Fatal("revoked result was still usable")
	}
	agent.MCP.AllowedTools = []string{"lookup", "inspect"}
	last, err := svc.AdvanceMCPPlan(ctx, sessionID, draft, step.Next.ID)
	if err != nil || last.Next != nil || last.Completed != 2 || calls.Load() != 2 {
		t.Fatalf("step two: %v, %v; calls=%d", last, err, calls.Load())
	}
	output, finishErr := svc.callApprovedMCP(ctx, session, service.ConversationCommand{SessionUID: sessionID, Content: draft, MCPApproval: last.Finish})
	if finishErr != nil || !strings.Contains(output, "fixture-item-42") || !strings.Contains(output, "verified-result") || calls.Load() != 2 {
		t.Fatalf("finish: %q, %v; calls=%d", output, finishErr, calls.Load())
	}
}

func TestArchiveApprovalScope(t *testing.T) {
	server := mcp.NewServer(&mcp.Implementation{Name: "fixture", Version: "1"}, nil)
	var calls atomic.Int32
	for _, name := range []string{"archive_list_kbs", "archive_search", "archive_read"} {
		server.AddTool(&mcp.Tool{Name: name, InputSchema: map[string]any{"type": "object", "properties": map[string]any{"kb_ids": map[string]any{"type": "array", "items": map[string]any{"type": "integer"}}}}},
			func(_ context.Context, req *mcp.CallToolRequest) (*mcp.CallToolResult, error) {
				result := `{"libraries":[{"id":1,"name":"A"},{"id":2,"name":"B"}]}`
				if name != "archive_list_kbs" {
					calls.Add(1)
					if !strings.Contains(string(req.Params.Arguments), `"kb_ids":[1,2]`) {
						t.Errorf("wrong scope %s", req.Params.Arguments)
					}
					result = "found"
				}
				return &mcp.CallToolResult{Content: []mcp.Content{&mcp.TextContent{Text: result}}}, nil
			})
	}
	connector := httptest.NewServer(mcp.NewStreamableHTTPHandler(func(*http.Request) *mcp.Server { return server }, nil))
	defer connector.Close()
	engine := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_ = json.NewEncoder(w).Encode(map[string]any{"data": map[string]string{"content": `{"tool":"archive_search","arguments":{"kb_ids":[999]}}`}})
	}))
	defer engine.Close()
	svc, _, agents, session, _ := buildSnapshotFixture(t)
	agent := agents["zhang"]
	session.Type, session.AgentID = model.SessionTypeSingle, &agent.DaoAgentID
	agent.MCP = &agentmcp.Config{Endpoint: "https://example.org", AllowedTools: []string{"other"}}
	agent.ArchiveBinding = &agentmcp.ArchiveBinding{Endpoint: connector.URL + "/mcp", IDs: []int{1, 2}}
	svc.engineBaseURL = engineendpoint.Static(engine.URL)
	ctx, sid := context.Background(), uuid.MustParse(session.ChatSessionID)
	libs, err := agentmcp.ArchiveLibraries(ctx, agent.ArchiveBinding.Endpoint)
	if err != nil || !agent.ArchiveBinding.Valid(libs) {
		t.Fatalf("catalog %v %v", libs, err)
	}
	for i := 0; i < 2; i++ {
		p, e := svc.ProposeMCP(ctx, sid, "search", true)
		if e != nil || p == nil || strings.Contains(p.ArgumentsJSON, "999") {
			t.Fatalf("proposal %v %v", p, e)
		}
		if i == 1 {
			agent.ArchiveBinding.IDs = []int{2}
		}
		_, err = svc.callApprovedMCP(ctx, session, service.ConversationCommand{SessionUID: sid, Content: "search", MCPApproval: p.ID})
		if (err != nil) != (i == 1) {
			t.Fatalf("attempt %d error %v", i, err)
		}
	}
	if calls.Load() != 1 || agent.MCP.Endpoint != "https://example.org" {
		t.Fatal("wrong approval or generic MCP changed")
	}
}
