package model

import (
	"time"

	"github.com/google/uuid"
)

// Connection status values (PRD P-1): Not tested until a test passes or
// fails, and again after the type, key or base URL changes.
const (
	ConnNotTested   = "not_tested"
	ConnConnected   = "connected"
	ConnUnreachable = "unreachable"
)

// AIConnection is an AI service the platform can call (PRD P-1, P-2,
// D-027). The key is sealed with ENCRYPTION_KEY and never leaves the API;
// KeyMask is what the screen shows.
type AIConnection struct {
	ID            uuid.UUID `gorm:"type:uuid;primaryKey"`
	Name          string
	Type          string
	BaseURL       string
	APIKeyEnc     []byte `gorm:"column:api_key_enc"`
	KeyMask       *string
	Status        string
	StatusMessage *string
	TestedAt      *time.Time
	CreatedBy     *uuid.UUID `gorm:"type:uuid"`
	UpdatedBy     *uuid.UUID `gorm:"type:uuid"`
	CreatedAt     time.Time
	UpdatedAt     time.Time
}

func (AIConnection) TableName() string { return "ai_connections" }

// Prompt kinds (PRD P-5).
const (
	PromptICAP  = "icap"
	PromptEssay = "essay"
)

// AIPrompt is one saved version of a system prompt. The current one is the
// highest version; results store the version they used (flow 9).
type AIPrompt struct {
	ID        uuid.UUID `gorm:"type:uuid;primaryKey"`
	Kind      string
	Version   int
	Text      string
	CreatedBy *uuid.UUID `gorm:"type:uuid"`
	CreatedAt time.Time
	UpdatedAt time.Time
}

func (AIPrompt) TableName() string { return "ai_prompts" }

// Audit areas: a Settings save, or one change to a connection.
const (
	AuditSettings   = "settings"
	AuditConnection = "connection"
)
