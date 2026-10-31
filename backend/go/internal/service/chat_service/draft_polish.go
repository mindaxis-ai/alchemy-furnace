package chat_service

import (
	"context"
	"strings"
	"unicode/utf8"

	ierr "github.com/alchemy-furnace/server/internal/errors"
	"github.com/alchemy-furnace/server/model"
	"github.com/google/uuid"
)

func draftPolishMessages(content string) []map[string]string {
	// 系统提示词统一使用英文，润色结果沿用草稿的原语言，不做翻译。
	return []map[string]string{
		{"role": "system", "content": "Rewrite the user's draft as a clear, concise question or request that is ready to send. Preserve the original intent, facts, requirements, and constraints. Do not answer the question or add information. Write in the same language as the original draft. Do not translate it. Output only the rewritten text."},
		{"role": "user", "content": content},
	}
}

func (s *Chat) PolishDraft(ctx context.Context, sessionUID uuid.UUID, content string) (string, ierr.Error) {
	content = strings.TrimSpace(content)
	if content == "" || utf8.RuneCountInString(content) > 16000 {
		return "", ierr.New(ierr.ErrorTypeInvalidRequest, "service.chat.polish_input", "润色草稿必须包含 1 到 16000 个字符")
	}
	session, err := s.GetSessionAgentInfo(ctx, sessionUID)
	if err != nil {
		return "", err
	}
	agentID := session.AgentID
	if session.Type == model.SessionTypeGroup {
		members, memberErr := s.ListMembers(ctx, sessionUID)
		if memberErr != nil {
			return "", memberErr
		}
		if len(members) > 0 {
			agentID = &members[0].AgentID
		}
	}
	if agentID == nil {
		return "", ierr.New(ierr.ErrorTypeInvalidRequest, "service.chat.polish_model", "会话没有可用的润色模型")
	}
	agentUID, parseErr := uuid.Parse(*agentID)
	if parseErr != nil {
		return "", ierr.ErrorServerInternalError("service.chat.polish_agent")
	}
	_, creds, agentErr := s.validateChatAgentAccess(ctx, agentUID)
	if agentErr != nil {
		return "", agentErr
	}
	result, callErr := s.callChatCompletion(ctx, draftPolishMessages(content), creds)
	result = strings.TrimSpace(result)
	if callErr != nil || result == "" {
		return "", ierr.New(ierr.ErrorTypeServerInternalError, "service.chat.polish_failed", "润色失败，请稍后重试")
	}
	return result, nil
}
