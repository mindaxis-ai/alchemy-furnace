package chat

import (
	"context"
	"fmt"
	"net/http"
	"slices"
	"strings"
	"time"
	_ "time/tzdata"

	"github.com/alchemy-furnace/server/internal/dao"
	"github.com/alchemy-furnace/server/internal/interface/service"
	"github.com/alchemy-furnace/server/model"
	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"gorm.io/gorm"
)

// StartScheduler shares the desktop gateway lifetime. MCP requires a separate
// interactive proposal and never executes from the timer.
func (cls *Chat) StartScheduler(ctx context.Context, routes *gin.RouterGroup, ready func() bool) {
	routes.GET("/scheduled-tasks", cls.listScheduledTasks)
	routes.POST("/scheduled-tasks", cls.createScheduledTask)
	routes.DELETE("/scheduled-tasks/:id", cls.cancelScheduledTask)
	routes.POST("/scheduled-executions/:id/proposal", cls.scheduledProposal)
	routes.POST("/scheduled-executions/:id/decision", cls.scheduledDecision)

	go func() {
		db := dao.GetDB()
		if err := db.WithContext(ctx).Model(&model.ScheduledExecution{}).Where("status = ?", "running").Update("status", "interrupted").Error; err != nil {
			return
		}
		ticker := time.NewTicker(time.Second)
		defer ticker.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case now := <-ticker.C:
				if ready() {
					cls.runDueTasks(ctx, db, now)
				}
			}
		}
	}()
}

func (cls *Chat) listScheduledTasks(c *gin.Context) {
	db := dao.GetDB().WithContext(c.Request.Context())
	tasks, executions := []model.ScheduledTask{}, []model.ScheduledExecution{}
	if db.Order("next_at").Limit(100).Find(&tasks).Error != nil ||
		db.Order("due_at DESC").Limit(100).Find(&executions).Error != nil {
		scheduleError(c, 500, "Could not load scheduled tasks")
		return
	}
	c.JSON(200, gin.H{"code": 0, "data": gin.H{"tasks": tasks, "executions": executions}})
}

func (cls *Chat) createScheduledTask(c *gin.Context) {
	var task model.ScheduledTask
	c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, 128<<10)
	if err := c.ShouldBindJSON(&task); err != nil {
		scheduleError(c, 400, "Invalid scheduled task")
		return
	}
	task.Prompt = strings.TrimSpace(task.Prompt)
	if _, err := time.LoadLocation(task.TimeZone); task.TimeZone == "" || err != nil ||
		task.NextAt == nil || !task.NextAt.After(time.Now()) || task.Prompt == "" || len(task.Prompt) > 16000 {
		scheduleError(c, 400, "Choose a future time, valid time zone, and a non-empty prompt")
		return
	}
	var agent model.DaoAgent
	db := dao.GetDB().WithContext(c.Request.Context())
	agentID, err := uuid.Parse(task.AgentID)
	if err != nil || db.Where("dao_agent_id = ? AND status = ?", agentID.String(), "active").Take(&agent).Error != nil ||
		(task.Skill != "" && !slices.Contains(agent.InstalledSkillNames, task.Skill)) {
		scheduleError(c, 400, "Choose an active agent and a skill enabled for that agent")
		return
	}
	task.ID = uuid.NewString()
	at := task.NextAt.UTC()
	task.NextAt = &at
	if db.Create(&task).Error != nil {
		scheduleError(c, 500, "Could not save scheduled task")
		return
	}
	c.JSON(200, gin.H{"code": 0, "data": task})
}

func (cls *Chat) cancelScheduledTask(c *gin.Context) {
	result := dao.GetDB().WithContext(c.Request.Context()).Model(&model.ScheduledTask{}).
		Where("id = ?", c.Param("id")).Update("next_at", nil)
	if result.Error != nil || result.RowsAffected == 0 {
		scheduleError(c, 404, "Could not cancel scheduled task")
		return
	}
	c.JSON(200, gin.H{"code": 0})
}

func scheduleError(c *gin.Context, status int, message string) {
	c.JSON(status, gin.H{"code": status, "message": message})
}

func nextScheduledTime(task model.ScheduledTask, now time.Time) *time.Time {
	if !task.Daily || task.NextAt == nil {
		return nil
	}
	loc, err := time.LoadLocation(task.TimeZone)
	if err != nil {
		return nil
	}
	due, localNow := task.NextAt.In(loc), now.In(loc)
	next := time.Date(localNow.Year(), localNow.Month(), localNow.Day(), due.Hour(), due.Minute(), due.Second(), 0, loc)
	if !next.After(now) {
		next = next.AddDate(0, 0, 1)
	}
	next = next.UTC()
	return &next
}

func (cls *Chat) runDueTasks(ctx context.Context, db *gorm.DB, now time.Time) {
	var tasks []model.ScheduledTask
	if db.WithContext(ctx).Where("next_at <= ?", now.UTC()).Order("next_at").Limit(16).Find(&tasks).Error != nil {
		return
	}
	for _, task := range tasks {
		if ctx.Err() != nil {
			return
		}
		content := task.Prompt
		if task.Skill != "" {
			content = fmt.Sprintf("/skill %s %s", task.Skill, content)
		}
		run := model.ScheduledExecution{ID: uuid.NewString(), TaskID: task.ID, DueAt: *task.NextAt, Status: "running", Content: content}
		if now.Sub(run.DueAt) > time.Minute {
			run.Status = "missed"
		}
		if err := db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
			result := tx.Model(&model.ScheduledTask{}).Where("id = ? AND next_at = ?", task.ID, *task.NextAt).
				Update("next_at", nextScheduledTime(task, now))
			if result.Error != nil {
				return result.Error
			}
			if result.RowsAffected != 1 {
				return gorm.ErrRecordNotFound
			}
			return tx.Create(&run).Error
		}); err != nil || run.Status == "missed" {
			continue
		}
		cls.startScheduledExecution(ctx, db, task, &run)
	}
}

func (cls *Chat) startScheduledExecution(ctx context.Context, db *gorm.DB, task model.ScheduledTask, run *model.ScheduledExecution) {
	ctx, cancel := context.WithTimeout(ctx, 3*time.Minute)
	defer cancel()
	var owner model.DaoAgent
	agentID, idErr := uuid.Parse(task.AgentID)
	if idErr != nil || db.WithContext(ctx).Where("dao_agent_id = ? AND status = ?", task.AgentID, "active").Take(&owner).Error != nil ||
		(task.Skill != "" && !slices.Contains(owner.InstalledSkillNames, task.Skill)) {
		cls.finishScheduledExecution(ctx, db, run.ID, "failed", "Agent or selected skill is unavailable")
		return
	}
	session, err := cls.chat.CreateSession(ctx, agentID)
	if err != nil {
		cls.finishScheduledExecution(ctx, db, run.ID, "failed", "Could not create the task conversation")
		return
	}
	run.SessionID = session.ChatSessionID
	if db.WithContext(ctx).Model(run).Update("session_id", run.SessionID).Error != nil {
		return
	}
	if task.UseMCP {
		cls.finishScheduledExecution(ctx, db, run.ID, "awaiting_approval", "")
		return
	}
	cls.executeScheduledTurn(ctx, db, *run, "")
}

func (cls *Chat) executeScheduledTurn(ctx context.Context, db *gorm.DB, run model.ScheduledExecution, approval string) {
	sessionID, err := uuid.Parse(run.SessionID)
	if err != nil {
		cls.finishScheduledExecution(ctx, db, run.ID, "failed", "Task conversation is unavailable")
		return
	}
	status, note := "failed", "The agent did not complete the task"
	cls.chat.RunConversation(ctx, service.ConversationCommand{
		SessionUID: sessionID, Content: run.Content, MCPApproval: approval,
	}, func(event string, _ any) {
		switch event {
		case "done":
			status, note = "completed", ""
		case "stopped":
			status, note = "interrupted", ""
		}
	})
	cls.finishScheduledExecution(ctx, db, run.ID, status, note)
}

func (cls *Chat) finishScheduledExecution(ctx context.Context, db *gorm.DB, id, status, note string) {
	ctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 5*time.Second)
	defer cancel()
	_ = db.WithContext(ctx).Model(&model.ScheduledExecution{}).Where("id = ?", id).
		Updates(map[string]any{"status": status, "error": note}).Error
}

func (cls *Chat) scheduledProposal(c *gin.Context) {
	var run model.ScheduledExecution
	db := dao.GetDB().WithContext(c.Request.Context())
	if db.Where("id = ? AND status = ?", c.Param("id"), "awaiting_approval").Take(&run).Error != nil {
		scheduleError(c, 404, "No scheduled execution is awaiting approval")
		return
	}
	sessionID, parseErr := uuid.Parse(run.SessionID)
	if parseErr != nil {
		scheduleError(c, 404, "Task conversation is unavailable")
		return
	}
	proposal, err := cls.chat.ProposeMCP(c.Request.Context(), sessionID, run.Content, false)
	if err != nil {
		scheduleError(c, 400, "Could not prepare an authorized MCP tool proposal")
		return
	}
	c.JSON(200, gin.H{"code": 0, "data": gin.H{"proposal": proposal}})
}

func (cls *Chat) scheduledDecision(c *gin.Context) {
	var body struct {
		Approval string `json:"approval"`
		Skip     bool   `json:"skip"`
	}
	c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, 1024)
	if err := c.ShouldBindJSON(&body); err != nil || (body.Approval == "") == !body.Skip {
		scheduleError(c, 400, "Approve one proposal or run without external tools")
		return
	}
	ctx, cancel := context.WithTimeout(c.Request.Context(), 3*time.Minute)
	defer cancel()
	db := dao.GetDB().WithContext(ctx)
	var run model.ScheduledExecution
	if db.Where("id = ? AND status = ?", c.Param("id"), "awaiting_approval").Take(&run).Error != nil {
		scheduleError(c, 404, "No scheduled execution is awaiting approval")
		return
	}
	result := db.Model(&run).Where("status = ?", "awaiting_approval").Update("status", "running")
	if result.Error != nil || result.RowsAffected != 1 {
		scheduleError(c, 409, "The task was already handled")
		return
	}
	cls.executeScheduledTurn(ctx, db, run, body.Approval)
	c.JSON(200, gin.H{"code": 0})
}
