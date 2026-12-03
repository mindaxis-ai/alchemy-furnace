package chat

import (
	"context"
	"testing"
	"time"

	"github.com/alchemy-furnace/server/internal/errors"
	"github.com/alchemy-furnace/server/internal/interface/service"
	"github.com/alchemy-furnace/server/model"
	"github.com/glebarez/sqlite"
	"github.com/google/uuid"
	"gorm.io/gorm"
)

type schedulerChat struct {
	service.Chat
	commands []service.ConversationCommand
}

func (s *schedulerChat) CreateSession(_ context.Context, id uuid.UUID) (*model.ChatSession, errors.Error) {
	return &model.ChatSession{ChatSessionID: uuid.NewString()}, nil
}

func (s *schedulerChat) RunConversation(_ context.Context, cmd service.ConversationCommand, emit func(string, any)) {
	s.commands = append(s.commands, cmd)
	emit("done", nil)
}

func TestScheduleClaimsOccurrenceAndWaitsForMCP(t *testing.T) {
	db, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{})
	if err != nil {
		t.Fatal(err)
	}
	conn, err := db.DB()
	if err != nil {
		t.Fatal(err)
	}
	conn.SetMaxOpenConns(1)
	defer conn.Close()
	if err := db.AutoMigrate(&model.DaoAgent{}, &model.ScheduledTask{}, &model.ScheduledExecution{}); err != nil {
		t.Fatal(err)
	}
	a := model.DaoAgent{Name: "scheduler", InstalledSkillNames: []string{"brief"}}
	if err := db.Create(&a).Error; err != nil {
		t.Fatal(err)
	}
	when := time.Now().UTC().Truncate(time.Second)
	for _, task := range []model.ScheduledTask{
		{ID: "ordinary", AgentID: a.DaoAgentID, Prompt: "hello", Skill: "brief", NextAt: &when, TimeZone: "UTC", Daily: true},
		{ID: "external", AgentID: a.DaoAgentID, Prompt: "lookup", Skill: "brief", NextAt: &when, TimeZone: "UTC", UseMCP: true},
	} {
		if err := db.Create(&task).Error; err != nil {
			t.Fatal(err)
		}
	}
	s := &schedulerChat{}
	h := New(s)
	h.runDueTasks(context.Background(), db, when)
	h.runDueTasks(context.Background(), db, when)
	if len(s.commands) != 1 || s.commands[0].Content != "/skill brief hello" || s.commands[0].MCPApproval != "" {
		t.Fatalf("commands: %#v", s.commands)
	}
	var results []model.ScheduledExecution
	if err := db.Order("task_id").Find(&results).Error; err != nil {
		t.Fatal(err)
	}
	if len(results) != 2 || results[0].Status != "awaiting_approval" || results[0].SessionID == "" || results[1].Status != "completed" {
		t.Fatalf("executions: %#v", results)
	}
	var task model.ScheduledTask
	if err := db.First(&task, "id = ?", "ordinary").Error; err != nil {
		t.Fatal(err)
	}
	if task.NextAt == nil || !task.NextAt.Equal(when.AddDate(0, 0, 1)) {
		t.Fatalf("next daily execution = %v", task.NextAt)
	}
}
