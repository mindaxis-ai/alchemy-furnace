package agent

import (
	"errors"
	"net/http"
	"slices"
	"strings"

	"github.com/alchemy-furnace/server/internal/agentmcp"
	"github.com/alchemy-furnace/server/internal/configuration"
	"github.com/alchemy-furnace/server/internal/dao"
	ierr "github.com/alchemy-furnace/server/internal/errors"
	"github.com/alchemy-furnace/server/internal/util/crypto"
	"github.com/alchemy-furnace/server/model"
	"github.com/alchemy-furnace/server/server/http/request"
	"github.com/alchemy-furnace/server/server/http/response"
	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
)

func loadMCPAgent(c *gin.Context) (*model.DaoAgent, *gorm.DB, ierr.Error) {
	id, err := parseUUID(c)
	if err != nil {
		return nil, nil, err
	}
	db := dao.GetDB().WithContext(c.Request.Context())
	var agent model.DaoAgent
	if err := db.Select("id", "mcp_config").Where("dao_agent_id = ?", id.String()).Take(&agent).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, nil, ierr.ErrorRecordNotFound("agent.mcp.agent_not_found")
		}
		return nil, nil, ierr.ErrorServerInternalError("agent.mcp.load")
	}
	return &agent, db, nil
}

func publicMCP(config *agentmcp.Config) any {
	if config == nil {
		return nil
	}
	return gin.H{"endpoint": config.Endpoint, "allowed_tools": config.AllowedTools, "has_token": config.EncryptedToken != ""}
}

func (cls *Agent) GetMCP(c *gin.Context) (response.Code, any, error) {
	agent, _, err := loadMCPAgent(c)
	if err != nil {
		return 0, nil, err
	}
	return response.Ok, gin.H{"config": publicMCP(agent.MCP)}, nil
}

func (cls *Agent) ConfigureMCP(c *gin.Context) (response.Code, any, error) {
	c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, 64<<10)
	var body struct {
		Endpoint     string   `json:"endpoint"`
		Token        *string  `json:"token"`
		AllowedTools []string `json:"allowed_tools"`
	}
	if err := request.ShouldBindJSON(c, &body); err != nil {
		return response.InvalidParams, nil, err
	}
	agent, db, err := loadMCPAgent(c)
	if err != nil {
		return 0, nil, err
	}
	body.Endpoint = strings.TrimSpace(body.Endpoint)
	if len(body.Endpoint) > 2048 || agentmcp.ValidateEndpoint(body.Endpoint) != nil || len(body.AllowedTools) > 100 {
		return 0, nil, ierr.New(ierr.ErrorTypeInvalidRequest, "agent.mcp.config", "MCP 服务地址必须使用 HTTPS，或使用本机回环 IP 的 HTTP 地址")
	}
	config := &agentmcp.Config{Endpoint: body.Endpoint, AllowedTools: []string{}}
	secret := configuration.Configuration.ModelKeySecret
	if agent.MCP != nil && agent.MCP.Endpoint == config.Endpoint && body.Token == nil {
		config.EncryptedToken = agent.MCP.EncryptedToken
	}
	if body.Token != nil && *body.Token != "" {
		if len(*body.Token) > 8192 || strings.ContainsAny(*body.Token, "\r\n") {
			return 0, nil, ierr.ErrorInvalidRequest("agent.mcp.token")
		}
		ciphertext, err := crypto.Encrypt(*body.Token, secret)
		if err != nil {
			return 0, nil, ierr.ErrorServerInternalError("agent.mcp.encrypt")
		}
		config.EncryptedToken = ciphertext
	}
	tools, discoverErr := discoverMCP(c, config)
	if discoverErr != nil {
		return 0, nil, discoverErr
	}
	for _, name := range body.AllowedTools {
		if !slices.ContainsFunc(tools, func(tool agentmcp.Tool) bool { return tool.Name == name }) {
			return 0, nil, ierr.New(ierr.ErrorTypeInvalidRequest, "agent.mcp.tool_missing", "服务未提供所选 MCP 工具")
		}
		if !slices.Contains(config.AllowedTools, name) {
			config.AllowedTools = append(config.AllowedTools, name)
		}
	}
	fields := []string{"MCP"}
	if agent.MCP == nil || agent.MCP.Endpoint != config.Endpoint || agent.MCP.EncryptedToken != config.EncryptedToken {
		agent.SkillMCPTools = nil
		fields = append(fields, "SkillMCPTools")
	}
	agent.MCP = config
	if err := db.Model(agent).Select(fields).Updates(agent).Error; err != nil {
		return 0, nil, ierr.ErrorServerInternalError("agent.mcp.store")
	}
	return response.Ok, gin.H{"config": publicMCP(config), "tools": tools}, nil
}

func (cls *Agent) DeleteMCP(c *gin.Context) (response.Code, any, error) {
	agent, db, err := loadMCPAgent(c)
	if err != nil {
		return 0, nil, err
	}
	if err := db.Model(agent).Updates(map[string]any{"mcp_config": nil, "skill_mcp_tools": nil}).Error; err != nil {
		return 0, nil, ierr.ErrorServerInternalError("agent.mcp.delete")
	}
	return response.Ok, gin.H{"config": nil}, nil
}

func (cls *Agent) DiscoverMCPTools(c *gin.Context) (response.Code, any, error) {
	agent, _, err := loadMCPAgent(c)
	if err != nil {
		return 0, nil, err
	}
	tools, err := discoverMCP(c, agent.MCP)
	if err != nil {
		return 0, nil, err
	}
	return response.Ok, tools, nil
}

func discoverMCP(c *gin.Context, config *agentmcp.Config) ([]agentmcp.Tool, ierr.Error) {
	if config == nil {
		return []agentmcp.Tool{}, nil
	}
	var token string
	if config.EncryptedToken != "" {
		var err error
		token, err = crypto.Decrypt(config.EncryptedToken, configuration.Configuration.ModelKeySecret)
		if err != nil {
			return nil, ierr.ErrorServerInternalError("agent.mcp.decrypt")
		}
	}
	tools, err := agentmcp.Discover(c.Request.Context(), config.Endpoint, token)
	if err != nil {
		return nil, ierr.New(ierr.ErrorTypeInvalidRequest, "agent.mcp.connection", "无法连接 MCP 服务或读取工具，请检查地址、凭证和服务状态")
	}
	return tools, nil
}
