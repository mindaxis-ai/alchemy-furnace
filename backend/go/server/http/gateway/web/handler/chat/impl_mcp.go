package chat

import (
	"net/http"

	"github.com/alchemy-furnace/server/server/http/request"
	"github.com/alchemy-furnace/server/server/http/response"
	"github.com/gin-gonic/gin"
)

func (cls *Chat) ProposeMCP(c *gin.Context) (response.Code, any, error) {
	uid, err := parseUUID(c)
	if err != nil {
		return response.InvalidParams, nil, err
	}
	var body struct {
		Archive bool   `json:"archive"`
		Content string `json:"content"`
	}
	c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, 384<<10)
	if err := request.ShouldBindJSON(c, &body); err != nil {
		return response.InvalidParams, nil, err
	}
	proposal, proposeErr := cls.chat.ProposeMCP(c.Request.Context(), uid, body.Content, body.Archive)
	if proposeErr != nil {
		return 0, nil, proposeErr
	}
	return response.Ok, gin.H{"proposal": proposal}, nil
}

func (cls *Chat) AdvanceMCPPlan(c *gin.Context) (response.Code, any, error) {
	uid, err := parseUUID(c)
	if err != nil {
		return response.InvalidParams, nil, err
	}
	var body struct {
		Content  string `json:"content"`
		Approval string `json:"approval"`
	}
	c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, 384<<10)
	if err := request.ShouldBindJSON(c, &body); err != nil {
		return response.InvalidParams, nil, err
	}
	step, stepErr := cls.chat.AdvanceMCPPlan(c.Request.Context(), uid, body.Content, body.Approval)
	if stepErr != nil {
		return 0, nil, stepErr
	}
	return response.Ok, step, nil
}
