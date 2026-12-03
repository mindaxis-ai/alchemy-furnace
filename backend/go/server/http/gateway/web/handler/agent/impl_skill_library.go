package agent

import (
	"io"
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
	"gorm.io/gorm/clause"
)

type librarySkill struct {
	Name           string   `json:"name"`
	Description    string   `json:"description"`
	Enabled        bool     `json:"enabled"`
	MCPTools       []string `json:"mcp_tools"`
	AvailableTools []string `json:"available_tools"`
}

func (cls *Agent) InstallSkillPackage(c *gin.Context) (response.Code, any, error) {
	raw, err := io.ReadAll(http.MaxBytesReader(c.Writer, c.Request.Body, agentskill.MaxPackageBytes))
	if err != nil {
		return 0, nil, ierr.ErrorInvalidRequest("skill.package.size")
	}
	pkg, err := agentskill.ParsePackage(raw)
	if err != nil {
		return 0, nil, ierr.New(ierr.ErrorTypeInvalidRequest, "skill.package.invalid", err.Error())
	}
	item := model.InstalledSkill{Name: pkg.Skill.Name, Description: pkg.Skill.Description, Package: pkg}
	result := dao.GetDB().WithContext(c.Request.Context()).Clauses(clause.OnConflict{DoNothing: true}).Create(&item)
	if result.Error != nil {
		return 0, nil, ierr.ErrorServerInternalError("skill.package.store")
	}
	if result.RowsAffected == 0 {
		return 0, nil, ierr.New(ierr.ErrorTypeInvalidRequest, "skill.package.exists", "A skill with this name is already installed")
	}
	return response.Ok, librarySkill{Name: item.Name, Description: item.Description}, nil
}

func (cls *Agent) ListSkillLibrary(c *gin.Context) (response.Code, any, error) {
	return skillLibrary(c, nil, nil)
}

func (cls *Agent) SetLibrarySkill(c *gin.Context) (response.Code, any, error) {
	c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, 1024)
	var body struct {
		Enabled  *bool     `json:"enabled" binding:"required"`
		MCPTools *[]string `json:"mcp_tools"`
	}
	if err := request.ShouldBindJSON(c, &body); err != nil {
		return response.InvalidParams, nil, err
	}
	return skillLibrary(c, body.Enabled, body.MCPTools)
}

func skillLibrary(c *gin.Context, enabled *bool, tools *[]string) (response.Code, any, error) {
	uid, err := parseUUID(c)
	if err != nil {
		return response.InvalidParams, nil, err
	}
	db := dao.GetDB().WithContext(c.Request.Context())
	var owner model.DaoAgent
	var items []model.InstalledSkill
	dbErr := db.Transaction(func(tx *gorm.DB) error {
		if err := tx.Select("id", "installed_skill_names", "skill_mcp_tools", "mcp_config").Where("dao_agent_id = ?", uid.String()).Take(&owner).Error; err != nil {
			return err
		}
		if err := tx.Select("name", "description").Order("name").Find(&items).Error; err != nil {
			return err
		}
		if enabled == nil {
			return nil
		}
		name := c.Param("name")
		if !slices.ContainsFunc(items, func(item model.InstalledSkill) bool { return item.Name == name }) {
			return gorm.ErrRecordNotFound
		}
		idx := slices.Index(owner.InstalledSkillNames, name)
		if *enabled && idx < 0 {
			owner.InstalledSkillNames = append(owner.InstalledSkillNames, name)
		} else if !*enabled && idx >= 0 {
			owner.InstalledSkillNames = slices.Delete(owner.InstalledSkillNames, idx, idx+1)
		}
		if tools != nil {
			if len(*tools) > 100 {
				return ierr.ErrorInvalidRequest("skill.library.tool_limit")
			}
			allowed := []string{}
			if owner.MCP != nil {
				allowed = owner.MCP.AllowedTools
			}
			selected := []string{}
			for _, tool := range *tools {
				if !slices.Contains(allowed, tool) {
					return ierr.New(ierr.ErrorTypeInvalidRequest, "skill.library.tool_not_allowed", "Choose tools already authorized for this agent")
				}
				if !slices.Contains(selected, tool) {
					selected = append(selected, tool)
				}
			}
			if owner.SkillMCPTools == nil {
				owner.SkillMCPTools = make(map[string][]string)
			}
			owner.SkillMCPTools[name] = selected
		}
		return tx.Model(&owner).Select("InstalledSkillNames", "SkillMCPTools").Updates(&owner).Error
	})
	if dbErr == gorm.ErrRecordNotFound {
		return 0, nil, ierr.ErrorRecordNotFound("skill.library.not_found")
	}
	if dbErr != nil {
		if typed, ok := dbErr.(ierr.Error); ok {
			return 0, nil, typed
		}
		return 0, nil, ierr.ErrorServerInternalError("skill.library.store")
	}
	out := make([]librarySkill, 0, len(items))
	for _, item := range items {
		available, selected := []string{}, []string{}
		if owner.MCP != nil {
			available = append(available, owner.MCP.AllowedTools...)
			for _, tool := range owner.SkillMCPTools[item.Name] {
				if slices.Contains(available, tool) {
					selected = append(selected, tool)
				}
			}
		}
		out = append(out, librarySkill{Name: item.Name, Description: item.Description,
			Enabled: slices.Contains(owner.InstalledSkillNames, item.Name), MCPTools: selected, AvailableTools: available})
	}
	return response.Ok, out, nil
}
