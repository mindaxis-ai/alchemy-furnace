package agent

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/alchemy-furnace/server/model"
	"github.com/alchemy-furnace/server/server/http/router"
	"github.com/gin-gonic/gin"
)

func TestImportSkillDoesNotChangeSavedSkillsOnInvalidInput(t *testing.T) {
	db := setupTestDB(t)
	agent := model.DaoAgent{Name: "reader"}
	if err := db.Create(&agent).Error; err != nil {
		t.Fatal(err)
	}
	r := gin.New()
	handler := &Agent{}
	r.POST("/agents/:uuid/skills", router.Wrapper(handler.ImportSkill))
	r.PUT("/agents/:uuid/skills/:name", router.Wrapper(handler.ToggleSkill))
	path := "/agents/" + agent.DaoAgentID + "/skills"
	valid := fmt.Sprintf(`{"markdown":%q}`, "---\nname: summarize\ndescription: Summarize text\n---\nUse three sentences.\n")
	if status, _ := postJSON(t, r, path, valid); status != http.StatusOK {
		t.Fatalf("import returned %d", status)
	}
	req := httptest.NewRequest(http.MethodPut, path+"/summarize", strings.NewReader(`{"enabled":true}`))
	req.Header.Set("Content-Type", "application/json")
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)
	if w.Code != http.StatusOK {
		t.Fatalf("toggle returned %d: %s", w.Code, w.Body)
	}
	if status, _ := postJSON(t, r, path, `{"markdown":"invalid"}`); status != http.StatusBadRequest {
		t.Fatalf("invalid import returned %d", status)
	}
	var saved model.DaoAgent
	if err := db.First(&saved, agent.ID).Error; err != nil {
		t.Fatal(err)
	}
	if len(saved.Skills) != 1 || !saved.Skills[0].Enabled || saved.Skills[0].Instructions != "Use three sentences." {
		t.Fatalf("unexpected saved skills: %#v", saved.Skills)
	}
}
