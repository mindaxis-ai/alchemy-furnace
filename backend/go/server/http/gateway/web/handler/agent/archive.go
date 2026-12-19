package agent

import (
	"errors"
	"strings"

	"github.com/alchemy-furnace/server/internal/agentmcp"
	"github.com/alchemy-furnace/server/internal/dao"
	ierr "github.com/alchemy-furnace/server/internal/errors"
	"github.com/alchemy-furnace/server/model"
	"github.com/alchemy-furnace/server/server/http/request"
	"github.com/alchemy-furnace/server/server/http/response"
	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
)

func archiveSetting(db *gorm.DB) (model.ArchiveSetting, error) {
	var setting model.ArchiveSetting
	err := db.First(&setting, 1).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return model.ArchiveSetting{ID: 1}, nil
	}
	return setting, err
}

func (cls *Agent) Archive(c *gin.Context) (response.Code, any, error) {
	db := dao.GetDB().WithContext(c.Request.Context())
	setting, err := archiveSetting(db)
	if err != nil {
		return 0, nil, ierr.ErrorServerInternalError("archive.load")
	}
	if c.Request.Method == "PUT" {
		var input struct {
			Endpoint *string `json:"endpoint" binding:"required"`
		}
		if err := request.ShouldBindJSON(c, &input); err != nil {
			return response.InvalidParams, nil, err
		}
		setting.Endpoint = strings.TrimSpace(*input.Endpoint)
	}
	libs := []agentmcp.Library{}
	if setting.Endpoint != "" {
		libs, err = agentmcp.ArchiveLibraries(c.Request.Context(), setting.Endpoint)
		if err != nil && c.Request.Method == "PUT" {
			return 0, nil, ierr.ErrorInvalidRequest("archive.unavailable")
		}
	}
	if c.Request.Method == "PUT" {
		err = db.Transaction(func(tx *gorm.DB) error {
			old, e := archiveSetting(tx)
			if e != nil {
				return e
			}
			if old.Endpoint != setting.Endpoint {
				if e = tx.Model(&model.DaoAgent{}).Where("archive_binding IS NOT NULL").Update("archive_binding", nil).Error; e != nil {
					return e
				}
			}
			return tx.Save(&setting).Error
		})
		if err != nil {
			return 0, nil, ierr.ErrorServerInternalError("archive.save")
		}
	}
	return response.Ok, gin.H{"endpoint": setting.Endpoint, "libraries": libs, "online": setting.Endpoint != "" && err == nil}, nil
}

func validateBinding(c *gin.Context, b *agentmcp.ArchiveBinding) ierr.Error {
	if b == nil {
		return nil
	}
	setting, err := archiveSetting(dao.GetDB().WithContext(c.Request.Context()))
	if err != nil || setting.Endpoint == "" || b.Endpoint != setting.Endpoint {
		return ierr.ErrorInvalidRequest("archive.changed")
	}
	libs, err := agentmcp.ArchiveLibraries(c.Request.Context(), setting.Endpoint)
	if err != nil || !b.Valid(libs) {
		return ierr.ErrorInvalidRequest("archive.invalid_selection")
	}
	return nil
}

func (cls *Agent) BindArchive(c *gin.Context) (response.Code, any, error) {
	id, err := parseUUID(c)
	if err != nil {
		return response.InvalidParams, nil, err
	}
	var input agentmcp.ArchiveBinding
	if err := request.ShouldBindJSON(c, &input); err != nil {
		return response.InvalidParams, nil, err
	}
	var binding *agentmcp.ArchiveBinding
	if input.IDs == nil {
		return 0, nil, ierr.ErrorInvalidRequest("archive.invalid_selection")
	}
	if len(input.IDs) > 0 {
		binding = &input
	}
	if err := validateBinding(c, binding); err != nil {
		return 0, nil, err
	}
	db := dao.GetDB().WithContext(c.Request.Context())
	result := db.Model(&model.DaoAgent{}).Where("dao_agent_id = ?", id.String()).Select("ArchiveBinding").Updates(&model.DaoAgent{ArchiveBinding: binding})
	if result.Error != nil || result.RowsAffected != 1 {
		return 0, nil, ierr.ErrorServerInternalError("archive.save")
	}
	return response.Ok, gin.H{"binding": binding}, nil
}
