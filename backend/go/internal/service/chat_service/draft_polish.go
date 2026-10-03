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
	return []map[string]string{
		{"role": "system", "content": "请将用户的提问整理成清晰、简洁、可直接发送的问题或请求。保留原意、事实、要求和约束。不要回答问题或添加信息。使用原文语言，只输出整理后的文本。"},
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
