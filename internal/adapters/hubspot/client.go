package hubspot

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"time"
)

type Client struct {
	BaseURL    string
	HTTPClient *http.Client
}

func New(baseURL string) *Client {
	return &Client{
		BaseURL:    baseURL,
		HTTPClient: &http.Client{Timeout: 15 * time.Second},
	}
}

type UpdateDealStageInput struct {
	DealID string
	Stage  string
}

type UpdateDealStageResult struct {
	StatusCode int             `json:"status_code"`
	Body       json.RawMessage `json:"body"`
}

// APIError signals a non-2xx HubSpot response. Retryable indicates whether the
// caller should retry (5xx, 429, network errors map to retryable=true).
type APIError struct {
	StatusCode int
	Body       string
	Retryable  bool
}

func (e *APIError) Error() string {
	return fmt.Sprintf("hubspot api error: status=%d body=%s", e.StatusCode, e.Body)
}

func (c *Client) UpdateDealStage(ctx context.Context, accessToken string, in UpdateDealStageInput) (*UpdateDealStageResult, error) {
	url := fmt.Sprintf("%s/crm/v3/objects/deals/%s", c.BaseURL, in.DealID)

	payload := map[string]any{
		"properties": map[string]string{"dealstage": in.Stage},
	}
	body, _ := json.Marshal(payload)

	req, err := http.NewRequestWithContext(ctx, http.MethodPatch, url, bytes.NewReader(body))
	if err != nil {
		return nil, err
	}
	req.Header.Set("Authorization", "Bearer "+accessToken)
	req.Header.Set("Content-Type", "application/json")

	resp, err := c.HTTPClient.Do(req)
	if err != nil {
		return nil, &APIError{StatusCode: 0, Body: err.Error(), Retryable: true}
	}
	defer resp.Body.Close()

	respBody, _ := io.ReadAll(resp.Body)

	if resp.StatusCode >= 200 && resp.StatusCode < 300 {
		return &UpdateDealStageResult{StatusCode: resp.StatusCode, Body: respBody}, nil
	}

	retryable := resp.StatusCode >= 500 || resp.StatusCode == http.StatusTooManyRequests
	return nil, &APIError{StatusCode: resp.StatusCode, Body: string(respBody), Retryable: retryable}
}
