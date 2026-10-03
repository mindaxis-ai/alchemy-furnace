package chat

import (
	"net/http"

	"github.com/alchemy-furnace/server/server/http/request"
	"github.com/alchemy-furnace/server/server/http/response"
	"github.com/gin-gonic/gin"
)

func (cls *Chat) PolishDraft(c *gin.Context) (response.Code, any, error) {
	uid, err := parseUUID(c)
	if err != nil {
		return response.InvalidParams, nil, err
	}
	var body struct {
		Content string `json:"content"`
	}
	c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, 256<<10)
	if bindErr := request.ShouldBindJSON(c, &body); bindErr != nil {
		return response.InvalidParams, nil, bindErr
	}
	content, polishErr := cls.chat.PolishDraft(c.Request.Context(), uid, body.Content)
	if polishErr != nil {
		return 0, nil, polishErr
	}
	return response.Ok, gin.H{"content": content}, nil
}
