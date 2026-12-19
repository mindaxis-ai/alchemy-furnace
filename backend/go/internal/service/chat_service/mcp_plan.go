package chat_service

import (
	"context"
	"encoding/json"
	"strings"
	"time"

	ierr "github.com/alchemy-furnace/server/internal/errors"
	"github.com/alchemy-furnace/server/internal/interface/service"
	"github.com/alchemy-furnace/server/model"
	"github.com/google/uuid"
)

const maxMCPPlanSteps = 3

func (s *Chat) AdvanceMCPPlan(ctx context.Context, sessionID uuid.UUID, draft, id string) (*service.MCPPlanStep, ierr.Error) {
	draft = strings.TrimSpace(draft)
	session, err := s.GetSessionAgentInfo(ctx, sessionID)
	if err != nil {
		return nil, err
	}
	if session.Type != model.SessionTypeSingle {
		return nil, ierr.ErrorInvalidRequest("service.chat.mcp_single_only")
	}
	approval, takeErr := s.takeMCPApproval(session, service.ConversationCommand{SessionUID: sessionID, Content: draft, MCPApproval: id})
	if takeErr != nil || approval.finish || len(approval.observations) >= maxMCPPlanSteps {
		return nil, ierr.ErrorInvalidRequest("service.chat.mcp_plan_invalid")
	}
	observation, callErr := s.executeMCPApproval(ctx, draft, approval)
	if callErr != nil {
		return nil, ierr.New(ierr.ErrorTypeInvalidRequest, "service.chat.mcp_plan_call_failed", "工具调用未能返回结果，请先检查服务状态")
	}
	results := append(approval.observations, json.RawMessage(observation))
	finishID := uuid.New()
	approval.observations = results
	approval.finish = true
	approval.args = nil
	approval.expires = time.Now().Add(5 * time.Minute)
	if !s.mcpApprovals.save(finishID, approval) {
		return nil, ierr.ErrorInvalidRequest("service.chat.mcp_pending_limit")
	}
	step := &service.MCPPlanStep{Finish: finishID.String(), Completed: len(results)}
	if len(results) < maxMCPPlanSteps {
		// If proposing the next step fails, keep the completed results usable.
		step.Next, _ = s.proposeMCP(ctx, sessionID, draft, &approval, approval.archive)
	}
	return step, nil
}
