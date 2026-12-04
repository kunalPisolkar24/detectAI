package jobs

import (
	"context"
	"encoding/json"
	"fmt"

	"github.com/kunalPisolkar24/detectAI/services/scheduler/internal/usersclient"
)

const sessionCleanupPath = "/users.v1.UserService/Cleanup"

// SessionCleanup deletes expired and long-revoked sessions in users.
type SessionCleanup struct{}

func (SessionCleanup) Name() string { return SessionCleanupName }

func (SessionCleanup) Run(ctx context.Context, client *usersclient.Client, params Parameters) (Result, error) {
	request := struct {
		BatchLimit int `json:"batchLimit"`
	}{BatchLimit: params.SessionCleanupBatchLimit}

	raw, err := client.Post(ctx, sessionCleanupPath, request)
	if err != nil {
		return Result{}, err
	}
	var response struct {
		Deleted int `json:"deleted"`
	}
	if err := json.Unmarshal(raw, &response); err != nil {
		return Result{}, fmt.Errorf("users: decode %s response: %w", sessionCleanupPath, err)
	}
	return Result{Deleted: response.Deleted}, nil
}
