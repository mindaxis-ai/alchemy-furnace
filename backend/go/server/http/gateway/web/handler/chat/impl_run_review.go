package chat

import (
	"net/http"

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
