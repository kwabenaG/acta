package models

import (
	"time"

	"github.com/google/uuid"
)

const (
	StatusPending   = "pending"
	StatusRunning   = "running"
	StatusSucceeded = "succeeded"
	StatusFailed    = "failed"

	ActionUpdateDealStage = "update_deal_stage"

	ProviderHubSpot = "hubspot"
)

type Integration struct {
	ID           uuid.UUID
	UserID       uuid.UUID
	Provider     string
	AccessToken  string
	RefreshToken *string
	ExpiresAt    *time.Time
}

type Task struct {
	ID             uuid.UUID
	UserID         uuid.UUID
	IdempotencyKey string
	Action         string
	Status         string
	InputJSON      []byte
	ResultJSON     []byte
	Error          *string
	CreatedAt      time.Time
	UpdatedAt      time.Time
}

type ExecuteRequest struct {
	UserID         string         `json:"user_id" binding:"required"`
	IdempotencyKey string         `json:"idempotency_key" binding:"required"`
	Action         string         `json:"action" binding:"required"`
	Data           map[string]any `json:"data" binding:"required"`
}

type ExecuteResponse struct {
	TaskID string         `json:"task_id"`
	Status string         `json:"status"`
	Result map[string]any `json:"result,omitempty"`
	Error  string         `json:"error,omitempty"`
	Cached bool           `json:"cached,omitempty"`
}
