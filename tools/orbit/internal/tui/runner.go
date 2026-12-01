package tui

import (
	"context"
	"os"

	"github.com/kunalPisolkar24/detectAI/tools/orbit/internal/engine"
	"github.com/kunalPisolkar24/detectAI/tools/orbit/internal/manifest"
)

type Runner interface {
	Run(ctx context.Context, stacks []manifest.Stack, plane, verb, account string) ([]engine.Result, error)
}

func accountFor(plane string) string {
	if plane == "aws" {
		if account := os.Getenv("ORBIT_ACCOUNT_ID"); account != "" {
			return account
		}
	}
	return "000000000000"
}
