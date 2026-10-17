package agent

import (
	"errors"
	"net/http"
	"slices"

	"github.com/alchemy-furnace/server/internal/agentskill"
	"github.com/alchemy-furnace/server/internal/dao"
	ierr "github.com/alchemy-furnace/server/internal/errors"
	"github.com/alchemy-furnace/server/model"
	"github.com/alchemy-furnace/server/server/http/request"
	"github.com/alchemy-furnace/server/server/http/response"
	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
)

func (cls *Agent) ListSkills(c *gin.Context) (response.Code, any, error) {
	return agentSkills(c, nil)
}

func (cls *Agent) ImportSkill(c *gin.Context) (response.Code, any, error) {
	c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, agentskill.MaxBytes*6+128)
	var body struct {
		Markdown string `json:"markdown"`
	}
	if err := request.ShouldBindJSON(c, &body); err != nil {
		return response.InvalidParams, nil, err
	}
	skill, err := agentskill.Parse(body.Markdown)
	if err != nil {
		return 0, nil, ierr.New(ierr.ErrorTypeInvalidRequest, "agent.skill.invalid", err.Error())
	}
	return agentSkills(c, func(skills []agentskill.Skill) ([]agentskill.Skill, error) {
		if slices.ContainsFunc(skills, func(s agentskill.Skill) bool { return s.Name == skill.Name }) {
			return nil, ierr.New(ierr.ErrorTypeInvalidRequest, "agent.skill.duplicate", "同名 Skill 已导入")
		}
		if len(skills) >= 8 {
			return nil, ierr.New(ierr.ErrorTypeInvalidRequest, "agent.skill.limit", "每个道人最多导入 8 个 Skill")
		}
		return append(skills, skill), nil
	})
}

func (cls *Agent) ToggleSkill(c *gin.Context) (response.Code, any, error) {
	c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, 1024)
	var body struct {
		Enabled *bool `json:"enabled" binding:"required"`
	}
	if err := request.ShouldBindJSON(c, &body); err != nil {
		return response.InvalidParams, nil, err
	}
	return updateSkill(c, body.Enabled)
}

func (cls *Agent) DeleteSkill(c *gin.Context) (response.Code, any, error) {
	return updateSkill(c, nil)
}

func updateSkill(c *gin.Context, enabled *bool) (response.Code, any, error) {
	return agentSkills(c, func(skills []agentskill.Skill) ([]agentskill.Skill, error) {
		idx := slices.IndexFunc(skills, func(skill agentskill.Skill) bool { return skill.Name == c.Param("name") })
		if idx == -1 {
			return nil, ierr.ErrorRecordNotFound("agent.skill.not_found")
		}
		if enabled == nil {
			return slices.Delete(skills, idx, idx+1), nil
		}
		skills[idx].Enabled = *enabled
		return skills, nil
	})
}

func agentSkills(c *gin.Context, mutate func([]agentskill.Skill) ([]agentskill.Skill, error)) (response.Code, any, error) {
	uid, err := parseUUID(c)
	if err != nil {
		return response.InvalidParams, nil, err
	}
	var agent model.DaoAgent
	db := dao.GetDB().WithContext(c.Request.Context())
	read := func(tx *gorm.DB) error {
		return tx.Select("id", "skills").Where("dao_agent_id = ?", uid.String()).Take(&agent).Error
	}
	var dbErr error
	if mutate == nil {
		dbErr = read(db)
	} else {
		dbErr = db.Transaction(func(tx *gorm.DB) error {
			if err := read(tx); err != nil {
				return err
			}
			skills, err := mutate(agent.Skills)
			if err != nil {
				return err
			}
			agent.Skills = skills
			return tx.Model(&agent).Select("Skills").Updates(&agent).Error
		})
	}
	if errors.Is(dbErr, gorm.ErrRecordNotFound) {
		return 0, nil, ierr.ErrorRecordNotFound("agent.skill.agent_not_found")
	}
	if dbErr != nil {
		var typed ierr.Error
		if errors.As(dbErr, &typed) {
			return 0, nil, typed
		}
		return 0, nil, ierr.ErrorServerInternalError("agent.skill.store")
	}
	if agent.Skills == nil {
		agent.Skills = []agentskill.Skill{}
	}
	return response.Ok, agent.Skills, nil
}
