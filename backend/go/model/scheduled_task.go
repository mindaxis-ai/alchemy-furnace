package model

import "time"

type ScheduledTask struct {
	ID       string     `json:"id" gorm:"primaryKey;size:36"`
	AgentID  string     `json:"agent_id" gorm:"size:36;index"`
	Prompt   string     `json:"prompt" gorm:"type:text"`
	Skill    string     `json:"skill"`
	NextAt   *time.Time `json:"next_at" gorm:"index"`
	TimeZone string     `json:"time_zone"`
	Daily    bool       `json:"daily"`
	UseMCP   bool       `json:"use_mcp"`
}

type ScheduledExecution struct {
	ID        string    `json:"id" gorm:"primaryKey;size:36"`
	TaskID    string    `json:"task_id" gorm:"size:36;uniqueIndex:scheduled_occurrence"`
	DueAt     time.Time `json:"due_at" gorm:"uniqueIndex:scheduled_occurrence"`
	Status    string    `json:"status"`
	SessionID string    `json:"session_id"`
	Content   string    `json:"content" gorm:"type:text"`
	Error     string    `json:"error"`
}
