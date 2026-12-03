package agent

import (
	"archive/zip"
	"bytes"
	"io"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/alchemy-furnace/server/model"
	"github.com/alchemy-furnace/server/server/http/router"
	"github.com/gin-gonic/gin"
)

func TestSkillLibrarySharesInstallationAndIsolatesAgentBinding(t *testing.T) {
	db := setupTestDB(t)
	if err := db.AutoMigrate(&model.InstalledSkill{}); err != nil {
		t.Fatal(err)
	}
	a, b := model.DaoAgent{Name: "A"}, model.DaoAgent{Name: "B"}
	for _, item := range []*model.DaoAgent{&a, &b} {
		if err := db.Create(item).Error; err != nil {
			t.Fatal(err)
		}
	}
	r := gin.New()
	h := &Agent{}
	r.POST("/skill-library", router.Wrapper(h.InstallSkillPackage))
	r.GET("/agents/:uuid/skill-library", router.Wrapper(h.ListSkillLibrary))
	r.PUT("/agents/:uuid/skill-library/:name", router.Wrapper(h.SetLibrarySkill))
	var buf bytes.Buffer
	z := zip.NewWriter(&buf)
	entry, err := z.Create("brief/SKILL.md")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := io.WriteString(entry, "---\nname: brief\ndescription: Write a brief\n---\nWrite a short brief."); err != nil {
		t.Fatal(err)
	}
	if err := z.Close(); err != nil {
		t.Fatal(err)
	}
	do := func(method, path string, body []byte, want string) {
		t.Helper()
		req := httptest.NewRequest(method, path, bytes.NewReader(body))
		req.Header.Set("Content-Type", "application/json")
		w := httptest.NewRecorder()
		r.ServeHTTP(w, req)
		if w.Code != http.StatusOK || !bytes.Contains(w.Body.Bytes(), []byte(want)) {
			t.Fatalf("%s %s: %d %s", method, path, w.Code, w.Body)
		}
	}
	do(http.MethodPost, "/skill-library", buf.Bytes(), `"name":"brief"`)
	pathA := "/agents/" + a.DaoAgentID + "/skill-library"
	pathB := "/agents/" + b.DaoAgentID + "/skill-library"
	do(http.MethodPut, pathA+"/brief", []byte(`{"enabled":true}`), `"enabled":true`)
	do(http.MethodGet, pathB, nil, `"enabled":false`)
	do(http.MethodGet, pathA, nil, `"enabled":true`)
}
