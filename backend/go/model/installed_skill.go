package model

import "github.com/alchemy-furnace/server/internal/agentskill"

type InstalledSkill struct {
	Name        string             `gorm:"primaryKey;size:64"`
	Description string             `gorm:"type:text;not null"`
	Package     agentskill.Package `gorm:"type:text;serializer:json;not null" json:"-"`
}
