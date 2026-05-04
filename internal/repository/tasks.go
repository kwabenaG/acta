package repository

import (
	"context"
	"errors"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/pecuno/agentexec/internal/models"
)

var ErrTaskNotFound = errors.New("task not found")

type TaskRepo struct{ DB *pgxpool.Pool }

func NewTaskRepo(db *pgxpool.Pool) *TaskRepo { return &TaskRepo{DB: db} }

func (r *TaskRepo) FindByIdempotencyKey(ctx context.Context, userID uuid.UUID, key string) (*models.Task, error) {
	row := r.DB.QueryRow(ctx, `
		SELECT id, user_id, idempotency_key, action, status, input_json, result_json, error, created_at, updated_at
		FROM tasks WHERE user_id = $1 AND idempotency_key = $2
	`, userID, key)

	var t models.Task
	err := row.Scan(&t.ID, &t.UserID, &t.IdempotencyKey, &t.Action, &t.Status,
		&t.InputJSON, &t.ResultJSON, &t.Error, &t.CreatedAt, &t.UpdatedAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, ErrTaskNotFound
	}
	if err != nil {
		return nil, err
	}
	return &t, nil
}

func (r *TaskRepo) Create(ctx context.Context, t *models.Task) error {
	_, err := r.DB.Exec(ctx, `
		INSERT INTO tasks (id, user_id, idempotency_key, action, status, input_json)
		VALUES ($1,$2,$3,$4,$5,$6)
	`, t.ID, t.UserID, t.IdempotencyKey, t.Action, t.Status, t.InputJSON)
	return err
}

func (r *TaskRepo) UpdateStatus(ctx context.Context, id uuid.UUID, status string, result []byte, errMsg *string) error {
	_, err := r.DB.Exec(ctx, `
		UPDATE tasks SET status=$2, result_json=$3, error=$4, updated_at=NOW()
		WHERE id=$1
	`, id, status, result, errMsg)
	return err
}

// TakeoverStale atomically claims a stuck `running` task whose updated_at is
// older than staleAfter. Returns true if this caller won the takeover.
// Single-process MVPs don't strictly need the WHERE-guard, but it's free
// insurance against accidental double execution.
func (r *TaskRepo) TakeoverStale(ctx context.Context, id uuid.UUID, staleAfter time.Duration) (bool, error) {
	tag, err := r.DB.Exec(ctx, `
		UPDATE tasks
		SET status='running', updated_at=NOW(), result_json=NULL, error=NULL
		WHERE id=$1 AND status='running' AND updated_at < NOW() - ($2 || ' seconds')::interval
	`, id, int(staleAfter.Seconds()))
	if err != nil {
		return false, err
	}
	return tag.RowsAffected() == 1, nil
}

func (r *TaskRepo) Heartbeat(ctx context.Context, id uuid.UUID) error {
	_, err := r.DB.Exec(ctx, `UPDATE tasks SET updated_at=NOW() WHERE id=$1 AND status='running'`, id)
	return err
}

func (r *TaskRepo) InsertStep(ctx context.Context, taskID uuid.UUID, attempt int, status string, req, resp []byte, errMsg *string, finishedAt time.Time) error {
	_, err := r.DB.Exec(ctx, `
		INSERT INTO task_steps (id, task_id, attempt, status, request_json, response_json, error, finished_at)
		VALUES ($1,$2,$3,$4,$5,$6,$7,$8)
	`, uuid.New(), taskID, attempt, status, req, resp, errMsg, finishedAt)
	return err
}
