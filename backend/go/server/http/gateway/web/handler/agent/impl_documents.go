package agent

import (
	"net/http"
	"strings"
	"unicode/utf8"

	"github.com/alchemy-furnace/server/internal/dao"
	ierr "github.com/alchemy-furnace/server/internal/errors"
	"github.com/alchemy-furnace/server/model"
	"github.com/alchemy-furnace/server/server/http/request"
	"github.com/alchemy-furnace/server/server/http/response"
	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"gorm.io/gorm"
)

func (cls *Agent) ListDocuments(c *gin.Context) (response.Code, any, error) {
	id, err := parseUUID(c)
	if err != nil {
		return 0, nil, err
	}
	items := []model.AgentDocument{}
	if err := dao.GetDB().WithContext(c.Request.Context()).Where("agent_id = ?", id.String()).
		Select("id", "title").Order("title, id").Limit(32).Find(&items).Error; err != nil {
		return 0, nil, ierr.ErrorServerInternalError("agent.documents.list")
	}
	return response.Ok, items, nil
}

func (cls *Agent) ImportDocument(c *gin.Context) (response.Code, any, error) {
	id, err := parseUUID(c)
	if err != nil {
		return 0, nil, err
	}
	c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, 400<<10)
	var body struct {
		Title string
		Text  string
	}
	if err := request.ShouldBindJSON(c, &body); err != nil {
		return response.InvalidParams, nil, err
	}
	body.Title, body.Text = strings.TrimSpace(body.Title), strings.TrimSpace(body.Text)
	if body.Title == "" || utf8.RuneCountInString(body.Title) > 240 || body.Text == "" ||
		len(body.Text) > 64<<10 || strings.ContainsRune(body.Text, 0) {
		return 0, nil, ierr.ErrorInvalidRequest("agent.documents.invalid")
	}
	doc := model.AgentDocument{ID: uuid.NewString(), AgentID: id.String(), Title: body.Title, Text: body.Text}
	errDB := dao.GetDB().WithContext(c.Request.Context()).Transaction(func(tx *gorm.DB) error {
		owner := tx.Model(&model.DaoAgent{}).Where("dao_agent_id = ?", id.String()).Update("documents_enabled", true)
		if owner.Error != nil {
			return owner.Error
		}
		if owner.RowsAffected == 0 {
			return ierr.ErrorRecordNotFound("agent.documents.owner")
		}
		var count int64
		if err := tx.Model(&model.AgentDocument{}).Where("agent_id = ?", id.String()).Count(&count).Error; err != nil {
			return err
		}
		if count >= 32 {
			return ierr.ErrorInvalidRequest("agent.documents.limit")
		}
		return tx.Create(&doc).Error
	})
	if e, ok := errDB.(ierr.Error); ok {
		return 0, nil, e
	}
	if errDB != nil {
		return 0, nil, ierr.ErrorServerInternalError("agent.documents.store")
	}
	return response.Ok, doc, nil
}

func (cls *Agent) DeleteDocument(c *gin.Context) (response.Code, any, error) {
	id, err := parseUUID(c)
	if err != nil {
		return 0, nil, err
	}
	result := dao.GetDB().WithContext(c.Request.Context()).
		Where("id = ? AND agent_id = ?", c.Param("document_id"), id.String()).Delete(&model.AgentDocument{})
	if result.Error != nil {
		return 0, nil, ierr.ErrorServerInternalError("agent.documents.delete")
	}
	if result.RowsAffected == 0 {
		return 0, nil, ierr.ErrorRecordNotFound("agent.documents.not_found")
	}
	return response.Ok, nil, nil
}
