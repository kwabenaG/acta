package repository

import (
	"context"
	"errors"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/pecuno/agentexec/internal/models"
)

var ErrIntegrationNotFound = errors.New("integration not found")

type IntegrationRepo struct{ DB *pgxpool.Pool }

func NewIntegrationRepo(db *pgxpool.Pool) *IntegrationRepo {
	return &IntegrationRepo{DB: db}
}

func (r *IntegrationRepo) GetByUserAndProvider(ctx context.Context, userID uuid.UUID, provider string) (*models.Integration, error) {
	row := r.DB.QueryRow(ctx, `
		SELECT id, user_id, provider, access_token, refresh_token, expires_at
		FROM integrations WHERE user_id = $1 AND provider = $2
	`, userID, provider)

	var i models.Integration
	err := row.Scan(&i.ID, &i.UserID, &i.Provider, &i.AccessToken, &i.RefreshToken, &i.ExpiresAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, ErrIntegrationNotFound
	}
	if err != nil {
		return nil, err
	}
	return &i, nil
}
