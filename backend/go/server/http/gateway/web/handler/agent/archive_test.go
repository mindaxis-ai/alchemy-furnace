package agent

import (
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/alchemy-furnace/server/internal/agentmcp"
	"github.com/alchemy-furnace/server/model"
	"github.com/gin-gonic/gin"
)

func TestDisconnectArchive(t *testing.T) {
	db := setupTestDB(t)
	if err := db.AutoMigrate(&model.ArchiveSetting{}); err != nil {
		t.Fatal(err)
	}
	setting := model.ArchiveSetting{ID: 1, Endpoint: "http://127.0.0.1:17831/mcp"}
	if err := db.Create(&setting).Error; err != nil {
		t.Fatal(err)
	}
	agent := model.DaoAgent{Name: "test", ArchiveBinding: &agentmcp.ArchiveBinding{Endpoint: setting.Endpoint, IDs: []int{1, 2}}, MCP: &agentmcp.Config{Endpoint: "https://example.org"}}
	if err := db.Create(&agent).Error; err != nil {
		t.Fatal(err)
	}
	c, _ := gin.CreateTestContext(httptest.NewRecorder())
	c.Request = httptest.NewRequest("PUT", "/archive", strings.NewReader(`{"endpoint":""}`))
	c.Request.Header.Set("Content-Type", "application/json")
	if _, _, err := new(Agent).Archive(c); err != nil {
		t.Fatal(err)
	}
	var stored model.DaoAgent
	if err := db.First(&stored).Error; err != nil || stored.ArchiveBinding != nil || stored.MCP == nil {
		t.Fatalf("unexpected binding %v %v", stored.ArchiveBinding, err)
	}
	if saved, err := archiveSetting(db); err != nil || saved.Endpoint != "" {
		t.Fatalf("still connected %v %v", saved, err)
	}
}
