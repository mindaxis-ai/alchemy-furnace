// Package chat 对话管理 HTTP 处理器(新网关;对齐 Luna-CY 模板 handler 分包风格)
// 路由: /api/v1/chat;路径参数 :uuid 为会话对外唯一标识
// SSE 流式对话为 RAW handler(不经 Wrapper,自行写出标准 SSE 事件)
package chat

import (
	"encoding/json"
	"net/http"
	"time"

	"github.com/alchemy-furnace/server/internal/errors"
	"github.com/alchemy-furnace/server/internal/interface/service"
	chatservice "github.com/alchemy-furnace/server/internal/service/chat_service"
	"github.com/alchemy-furnace/server/model"
	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"go.uber.org/zap"
)

// Chat 对话处理器
type Chat struct {
	chat service.Chat
}

// New 构造对话处理器
func New(chat service.Chat) *Chat {
	return &Chat{chat: chat}
}

// ---------- 响应 DTO ----------

// SessionResponse 会话响应 DTO:id/agent_id 输出 UUID 字符串,不泄露数字主键
// 单聊身份:agent_id/agent_name/agent_avatar/agent_status 只对单聊输出,群聊为空或省略
type SessionResponse struct {
	ID             string            `json:"id"`
	Type           string            `json:"type"` // single | group
	AgentID        string            `json:"agent_id"`
	AgentName      string            `json:"agent_name,omitempty"`
	AgentAvatar    string            `json:"agent_avatar,omitempty"`
	AgentStatus    string            `json:"agent_status,omitempty"`
	ArchiveEnabled bool              `json:"archive_enabled,omitempty"`
	MCPEnabled     bool              `json:"mcp_enabled,omitempty"`
	Title          string            `json:"title"`
	Avatar         string            `json:"avatar,omitempty"`
	Members        []*MemberResponse `json:"members,omitempty"`
	CreatedAt      time.Time         `json:"created_at"`
	UpdatedAt      time.Time         `json:"updated_at"`
}

// MemberResponse 群成员 DTO(前端抽屉展示用)
type MemberResponse struct {
	AgentID     string `json:"agent_id"`
	Name        string `json:"name"`
	Avatar      string `json:"avatar"`
	Proactivity int    `json:"proactivity"`
	Status      string `json:"status"`
}

// MessageResponse 消息响应 DTO:id 输出消息 UUID;session_id 不输出
type MessageResponse struct {
	ID        string        `json:"id"`
	Role      string        `json:"role"`
	Content   string        `json:"content"`
	Feedback  int           `json:"feedback,omitempty"`
	AgentID   string        `json:"agent_id,omitempty"`
	AgentName string        `json:"agent_name,omitempty"`
	Mentions  model.JSONMap `json:"mentions,omitempty"`
	CreatedAt time.Time     `json:"created_at"`
}

// toSessionResponse 内部模型 -> 对外 DTO(agent 需预加载以取 UUID)
// 单聊才输出 agent_id/agent_name/agent_avatar/agent_status;群聊身份仅经 members
func toSessionResponse(s *model.ChatSession) *SessionResponse {
	typeStr := s.Type
	if typeStr == "" {
		typeStr = model.SessionTypeSingle
	}
	response := &SessionResponse{
		ID:        s.ChatSessionID,
		Type:      typeStr,
		Title:     s.Title,
		Avatar:    s.Avatar,
		CreatedAt: s.CreatedAt,
		UpdatedAt: s.UpdatedAt,
	}
	if s.AgentID != nil {
		response.AgentID = s.Agent.DaoAgentID
		response.AgentName = s.Agent.Name
		response.AgentAvatar = s.Agent.Avatar
		response.AgentStatus = s.Agent.Status
		response.ArchiveEnabled = s.Agent.ArchiveBinding != nil && len(s.Agent.ArchiveBinding.IDs) > 0
		response.MCPEnabled = s.Agent.MCP != nil && len(s.Agent.MCP.AllowedTools) > 0
	}
	if len(s.Members) > 0 {
		members := make([]*model.SessionMember, 0, len(s.Members))
		for i := range s.Members {
			members = append(members, &s.Members[i])
		}
		response.Members = toMemberResponseList(members)
	}
	return response
}

// toSessionResponseList 批量转换
func toSessionResponseList(sessions []*model.ChatSession) []*SessionResponse {
	list := make([]*SessionResponse, 0, len(sessions))
	for _, s := range sessions {
		list = append(list, toSessionResponse(s))
	}
	return list
}

// toMessageResponse 内部模型 -> 对外 DTO
func toMessageResponse(m *model.ChatMessage) *MessageResponse {
	r := &MessageResponse{
		ID:        m.ChatMessageID,
		Role:      m.Role,
		Content:   m.Content,
		Feedback:  m.Feedback,
		Mentions:  m.Mentions,
		CreatedAt: m.CreatedAt,
	}
	if m.AgentID != nil && m.Agent != nil {
		r.AgentID = m.Agent.DaoAgentID
		r.AgentName = m.Agent.Name
	}
	return r
}

// toMemberResponse 群成员 → DTO
func toMemberResponse(m *model.SessionMember) *MemberResponse {
	return &MemberResponse{
		AgentID:     m.Agent.DaoAgentID,
		Name:        m.Agent.Name,
		Avatar:      m.Agent.Avatar,
		Proactivity: m.Agent.Proactivity,
		Status:      m.Agent.Status,
	}
}

// toMemberResponseList 批量转换
func toMemberResponseList(members []*model.SessionMember) []*MemberResponse {
	list := make([]*MemberResponse, 0, len(members))
	for _, m := range members {
		list = append(list, toMemberResponse(m))
	}
	return list
}

// toSessionResponseWithMembers 单聊+群聊通用,群聊带 members
func toSessionResponseWithMembers(s *model.ChatSession, members []*model.SessionMember) *SessionResponse {
	r := toSessionResponse(s)
	if len(members) > 0 {
		r.Members = toMemberResponseList(members)
	}
	return r
}

// toMessageResponseList 批量转换
func toMessageResponseList(messages []*model.ChatMessage) []*MessageResponse {
	list := make([]*MessageResponse, 0, len(messages))
	for _, m := range messages {
		list = append(list, toMessageResponse(m))
	}
	return list
}

// ---------- 路径参数解析 ----------

// parseUUID 解析 :uuid 路径参数(会话);非法形态返回 400
func parseUUID(c *gin.Context) (uuid.UUID, errors.Error) {
	uid, err := uuid.Parse(c.Param("uuid"))
	if err != nil {
		return uuid.Nil, errors.New(errors.ErrorTypeInvalidRequest, "handler.chat.uuid_parse", "会话ID格式不正确")
	}
	return uid, nil
}

// ---------- SSE 工具 ----------

// sseHeartbeatInterval 等待上游超过该间隔则发送注释心跳(防代理空闲超时)
const sseHeartbeatInterval = 25 * time.Second

// setSSEHeaders 设置 SSE 响应头(X-Accel-Buffering: no 指示 nginx 不缓冲)
func setSSEHeaders(c *gin.Context) {
	c.Header("Content-Type", "text/event-stream")
	c.Header("Cache-Control", "no-cache")
	c.Header("Connection", "keep-alive")
	c.Header("X-Accel-Buffering", "no")
}

// sseWriteEvent 写入一条标准 SSE 事件(event + data 双行,空行分隔)并立即 Flush
func sseWriteEvent(w http.ResponseWriter, flusher http.Flusher, event string, payload interface{}) {
	data, err := json.Marshal(payload)
	if err != nil {
		zap.L().Warn("[炼丹炉] SSE 事件序列化失败", zap.String("event", event), zap.Error(err))
		return
	}
	if _, err := w.Write([]byte("event: " + event + "\ndata: " + string(data) + "\n\n")); err != nil {
		zap.L().Warn("[炼丹炉] SSE 事件写入失败", zap.String("event", event), zap.Error(err))
	}
	flusher.Flush()
}

// sseWriteComment 写入 SSE 注释行(心跳,客户端解析器应忽略)并立即 Flush
func sseWriteComment(w http.ResponseWriter, flusher http.Flusher, comment string) {
	if _, err := w.Write([]byte(": " + comment + "\n\n")); err != nil {
		zap.L().Warn("[炼丹炉] SSE 心跳写入失败", zap.Error(err))
	}
	flusher.Flush()
}

// ssePayload 事件数据载体(chunk: {"content": "..."}, done: {}, error/stopped: {"content": "..."})
type ssePayload struct {
	Content   string                         `json:"content,omitempty"`
	ErrorCode string                         `json:"error_code,omitempty"`
	Terminal  bool                           `json:"terminal,omitempty"`
	Recovery  chatservice.StreamRecoveryMode `json:"recovery,omitempty"`
}
