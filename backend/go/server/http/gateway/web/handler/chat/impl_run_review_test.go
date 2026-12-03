package chat

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/alchemy-furnace/server/internal/dao"
	"github.com/alchemy-furnace/server/model"
	"github.com/alchemy-furnace/server/server/http/router"
	"github.com/gin-gonic/gin"
	"github.com/glebarez/sqlite"
	"github.com/google/uuid"
	"gorm.io/gorm"
)

func TestFeedbackOnlyChangesAssistantMessageInSameSession(t *testing.T) {
	db, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{})
	if err != nil {
		t.Fatal(err)
	}
	conn, err := db.DB()
	if err != nil {
		t.Fatal(err)
	}
	conn.SetMaxOpenConns(1)
	t.Cleanup(func() { _ = conn.Close() })
	if err := db.AutoMigrate(&model.ChatMessage{}); err != nil {
		t.Fatal(err)
	}
	before := dao.DB
	dao.DB = db
	t.Cleanup(func() { dao.DB = before })
	session := uuid.NewString()
	answer := model.ChatMessage{ChatMessageID: uuid.NewString(), SessionID: session, Role: "assistant", Content: "reply"}
	if err := db.Create(&answer).Error; err != nil {
		t.Fatal(err)
	}
	r := gin.New()
	h := &Chat{}
	r.PUT("/sessions/:uuid/messages/:message_id/feedback", router.Wrapper(h.SetFeedback))
	rate := func(id, value string, want int) {
		t.Helper()
		req := httptest.NewRequest(http.MethodPut, "/sessions/"+id+"/messages/"+answer.ChatMessageID+"/feedback", strings.NewReader(value))
		req.Header.Set("Content-Type", "application/json")
		w := httptest.NewRecorder()
		r.ServeHTTP(w, req)
		if w.Code != want {
			t.Fatalf("status = %d; response = %s", w.Code, w.Body)
		}
	}
	rate(uuid.NewString(), `{"rating":-1}`, http.StatusNotFound)
	rate(session, `{"rating":2}`, http.StatusBadRequest)
	rate(session, `{"rating":1}`, http.StatusOK)
	if err := db.First(&answer, answer.ID).Error; err != nil || answer.Feedback != 1 {
		t.Fatalf("saved rating = %d, err = %v", answer.Feedback, err)
	}
}
