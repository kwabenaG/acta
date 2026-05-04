package services

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"github.com/google/uuid"
	"github.com/pecuno/agentexec/internal/adapters/hubspot"
	"github.com/pecuno/agentexec/internal/models"
	"github.com/pecuno/agentexec/internal/repository"
)

const (
	maxAttempts = 3
	// staleAfter: a `running` task whose updated_at is older than this is
	// assumed to belong to a crashed process and may be re-executed.
	// Must comfortably exceed worst-case attempt time (HubSpot 15s timeout
	// + backoff between retries).
	staleAfter = 60 * time.Second
)

type Executor struct {
	Tasks        *repository.TaskRepo
	Integrations *repository.IntegrationRepo
	HubSpot      *hubspot.Client
}

func NewExecutor(t *repository.TaskRepo, i *repository.IntegrationRepo, h *hubspot.Client) *Executor {
	return &Executor{Tasks: t, Integrations: i, HubSpot: h}
}

func (e *Executor) Execute(ctx context.Context, req models.ExecuteRequest) (*models.ExecuteResponse, error) {
	userID, err := uuid.Parse(req.UserID)
	if err != nil {
		return nil, fmt.Errorf("invalid user_id: %w", err)
	}

	if req.Action != models.ActionUpdateDealStage {
		return nil, fmt.Errorf("unsupported action: %s", req.Action)
	}

	inputJSON, _ := json.Marshal(req.Data)

	task, err := e.resolveTask(ctx, userID, req.IdempotencyKey, req.Action, inputJSON)
	if err != nil {
		return nil, err
	}
	// resolveTask returns nil when an existing terminal/fresh-running row
	// should be returned to the caller as-is.
	if task == nil {
		existing, _ := e.Tasks.FindByIdempotencyKey(ctx, userID, req.IdempotencyKey)
		return responseFromTask(existing, true), nil
	}

	integ, err := e.Integrations.GetByUserAndProvider(ctx, userID, models.ProviderHubSpot)
	if err != nil {
		msg := err.Error()
		_ = e.Tasks.UpdateStatus(ctx, task.ID, models.StatusFailed, nil, &msg)
		return &models.ExecuteResponse{TaskID: task.ID.String(), Status: models.StatusFailed, Error: msg}, nil
	}

	dealID, _ := req.Data["deal_id"].(string)
	stage, _ := req.Data["stage"].(string)
	if dealID == "" || stage == "" {
		msg := "data.deal_id and data.stage are required"
		_ = e.Tasks.UpdateStatus(ctx, task.ID, models.StatusFailed, nil, &msg)
		return &models.ExecuteResponse{TaskID: task.ID.String(), Status: models.StatusFailed, Error: msg}, nil
	}

	result, runErr := e.runWithRetry(ctx, task.ID, integ.AccessToken, hubspot.UpdateDealStageInput{
		DealID: dealID, Stage: stage,
	})

	if runErr != nil {
		msg := runErr.Error()
		_ = e.Tasks.UpdateStatus(ctx, task.ID, models.StatusFailed, nil, &msg)
		return &models.ExecuteResponse{TaskID: task.ID.String(), Status: models.StatusFailed, Error: msg}, nil
	}

	resultJSON, _ := json.Marshal(result)
	_ = e.Tasks.UpdateStatus(ctx, task.ID, models.StatusSucceeded, resultJSON, nil)

	return &models.ExecuteResponse{
		TaskID: task.ID.String(),
		Status: models.StatusSucceeded,
		Result: map[string]any{"status_code": result.StatusCode, "body": json.RawMessage(result.Body)},
	}, nil
}

// resolveTask handles the four idempotency cases:
//   - no existing row → create a new running task and return it
//   - existing terminal (succeeded/failed) → return nil (caller serves cached)
//   - existing fresh running → return nil (caller serves the in-flight row)
//   - existing stale running → take it over and return the same row to re-run
func (e *Executor) resolveTask(ctx context.Context, userID uuid.UUID, key, action string, inputJSON []byte) (*models.Task, error) {
	existing, err := e.Tasks.FindByIdempotencyKey(ctx, userID, key)
	if err != nil && !errors.Is(err, repository.ErrTaskNotFound) {
		return nil, err
	}

	if existing != nil {
		switch existing.Status {
		case models.StatusSucceeded, models.StatusFailed:
			return nil, nil
		case models.StatusRunning:
			if time.Since(existing.UpdatedAt) < staleAfter {
				return nil, nil
			}
			won, terr := e.Tasks.TakeoverStale(ctx, existing.ID, staleAfter)
			if terr != nil {
				return nil, terr
			}
			if !won {
				// Another caller beat us to it (or status flipped). Serve whatever's there.
				return nil, nil
			}
			return existing, nil
		}
	}

	task := &models.Task{
		ID:             uuid.New(),
		UserID:         userID,
		IdempotencyKey: key,
		Action:         action,
		Status:         models.StatusRunning,
		InputJSON:      inputJSON,
	}
	if err := e.Tasks.Create(ctx, task); err != nil {
		// Lost the insert race against a concurrent caller. Defer to whatever they wrote.
		return nil, nil
	}
	return task, nil
}

func (e *Executor) runWithRetry(ctx context.Context, taskID uuid.UUID, token string, in hubspot.UpdateDealStageInput) (*hubspot.UpdateDealStageResult, error) {
	reqJSON, _ := json.Marshal(in)

	var lastErr error
	for attempt := 1; attempt <= maxAttempts; attempt++ {
		// Heartbeat before each attempt so a long-running call doesn't
		// look stale to a concurrent retry.
		_ = e.Tasks.Heartbeat(ctx, taskID)

		res, err := e.HubSpot.UpdateDealStage(ctx, token, in)
		now := time.Now().UTC()

		if err == nil {
			respJSON, _ := json.Marshal(res)
			_ = e.Tasks.InsertStep(ctx, taskID, attempt, models.StatusSucceeded, reqJSON, respJSON, nil, now)
			return res, nil
		}

		errMsg := err.Error()
		_ = e.Tasks.InsertStep(ctx, taskID, attempt, models.StatusFailed, reqJSON, nil, &errMsg, now)
		lastErr = err

		var apiErr *hubspot.APIError
		if errors.As(err, &apiErr) && !apiErr.Retryable {
			return nil, err
		}

		if attempt < maxAttempts {
			backoff := time.Duration(1<<(attempt-1)) * time.Second
			select {
			case <-ctx.Done():
				return nil, ctx.Err()
			case <-time.After(backoff):
			}
		}
	}
	return nil, lastErr
}

func responseFromTask(t *models.Task, cached bool) *models.ExecuteResponse {
	resp := &models.ExecuteResponse{
		TaskID: t.ID.String(),
		Status: t.Status,
		Cached: cached,
	}
	if t.Error != nil {
		resp.Error = *t.Error
	}
	if len(t.ResultJSON) > 0 {
		var r map[string]any
		if err := json.Unmarshal(t.ResultJSON, &r); err == nil {
			resp.Result = r
		}
	}
	return resp
}
