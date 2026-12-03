package model

type AgentDocument struct {
	ID      string   `json:"id" gorm:"primaryKey;size:36"`
	AgentID string   `json:"-" gorm:"size:36;index"`
	Title   string   `json:"title" gorm:"size:240"`
	Text    string   `json:"-" gorm:"type:text"`
	Agent   DaoAgent `json:"-" gorm:"foreignKey:AgentID;references:DaoAgentID;constraint:OnDelete:CASCADE;"`
}
