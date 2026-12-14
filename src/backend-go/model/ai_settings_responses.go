package model

import (
	"github.com/google/uuid"

	"github.com/indonesia-ai-institute/ai-learning-platform/backend-go/utils"
)

// AIConnectionResponse is a row of the connections table (PRD P-1). It
// never carries the key, only its mask.
type AIConnectionResponse struct {
	ID            uuid.UUID     `json:"id"`
	Name          string        `json:"name"`
	Type          string        `json:"type"`
	BaseURL       string        `json:"base_url"`
	KeyMask       *string       `json:"key_mask"`
	Status        string        `json:"status"`
	StatusMessage *string       `json:"status_message"`
	TestedAt      *utils.PyTime `json:"tested_at"`
	// UsedBy names the jobs that use it ("Chat model", ...).
	UsedBy []string `json:"used_by"`
}

type AIConnectionsResponse struct {
	Connections []AIConnectionResponse `json:"connections"`
}

// AIConnectionInUseResponse is the 409 of removing a connection a job
// uses (P-3).
type AIConnectionInUseResponse struct {
	Message string   `json:"message"`
	UsedBy  []string `json:"used_by"`
}

type ChatModelSettingsResponse struct {
	ConnectionID *uuid.UUID `json:"connection_id"`
	Model        *string    `json:"model"`
	Temperature  float64    `json:"temperature"`
	MaxTokens    int        `json:"max_tokens"`
	Multimodal   bool       `json:"multimodal"`
}

type PromptSettingsResponse struct {
	ConnectionID  *uuid.UUID `json:"connection_id"`
	Model         *string    `json:"model"`
	Prompt        string     `json:"prompt"`
	Version       int        `json:"version"`
	DefaultPrompt string     `json:"default_prompt"`
}

// AdminSettingsResponse is the whole Settings page: General (P-0) and AI
// providers (P-4, P-5).
type AdminSettingsResponse struct {
	General LiteracySettingsResponse  `json:"general"`
	Chat    ChatModelSettingsResponse `json:"chat"`
	ICAP    PromptSettingsResponse    `json:"icap"`
	Essay   PromptSettingsResponse    `json:"essay"`
}
