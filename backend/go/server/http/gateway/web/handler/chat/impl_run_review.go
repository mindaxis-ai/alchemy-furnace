package chat

import (
	"net/http"
	"time"

	"github.com/alchemy-furnace/server/internal/dao"
	ierr "github.com/alchemy-furnace/server/internal/errors"
	"github.com/alchemy-furnace/server/model"
	"github.com/alchemy-furnace/server/server/http/request"
	"github.com/alchemy-furnace/server/server/http/response"
	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
)

func (cls *Chat) SetFeedback(c *gin.Context) (response.Code, any, error) {
	session, err := parseUUID(c)
	if err != nil {
		return 0, nil, err
	}
	message, parseErr := uuid.Parse(c.Param("message_id"))
	if parseErr != nil {
		return 0, nil, ierr.ErrorInvalidRequest("chat.feedback.message")
	}
	var body struct {
		Rating *int `json:"rating" binding:"required"`
	}
	c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, 1024)
	if err := request.ShouldBindJSON(c, &body); err != nil {
		return 0, nil, err
	}
	if *body.Rating < -1 || *body.Rating > 1 {
		return 0, nil, ierr.ErrorInvalidRequest("chat.feedback.rating")
	}
	result := dao.GetDB().WithContext(c.Request.Context()).Model(&model.ChatMessage{}).
		Where("session_id = ? AND chat_message_id = ? AND role = ?", session.String(), message.String(), "assistant").
		UpdateColumn("feedback", *body.Rating)
	if result.Error != nil {
		return 0, nil, ierr.ErrorServerInternalError("chat.feedback.store")
	}
	if result.RowsAffected == 0 {
		return 0, nil, ierr.ErrorRecordNotFound("chat.feedback.message")
	}
	return response.Ok, gin.H{"rating": *body.Rating}, nil
}

func (cls *Chat) ListRunSummaries(c *gin.Context) (response.Code, any, error) {
	session, err := parseUUID(c)
	if err != nil {
		return 0, nil, err
	}
	var rows []model.ChatRun
	if err := dao.GetDB().WithContext(c.Request.Context()).Where("session_id = ?", session.String()).
		Order("created_at DESC,id DESC").Limit(30).Find(&rows).Error; err != nil {
		return 0, nil, ierr.ErrorServerInternalError("chat.runs.list")
	}
	type summary struct {
		ID        string    `json:"id"`
		Status    string    `json:"status"`
		StartedAt time.Time `json:"started_at"`
		ElapsedMs *int64    `json:"elapsed_ms,omitempty"`
	}
	out := make([]summary, 0, len(rows))
	for _, run := range rows {
		item := summary{ID: run.ChatRunID, Status: run.Status, StartedAt: run.CreatedAt}
		if run.Status != model.ChatRunStatusRunning && run.Status != model.ChatRunStatusPending {
			value := max(0, run.UpdatedAt.Sub(run.CreatedAt).Milliseconds())
			item.ElapsedMs = &value
		}
		out = append(out, item)
	}
	return response.Ok, out, nil
}
