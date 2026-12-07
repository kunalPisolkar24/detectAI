// Package inference holds the use cases for the inference facade:
// authenticated pass-throughs to the inference service.
package inference

import (
	"context"

	inferenceclient "github.com/kunalPisolkar24/detectAI/services/users/internal/platform/client/inference"
	inferencev1 "github.com/kunalPisolkar24/detectAI/services/users/proto/inference"
)

type Service struct {
	client inferenceclient.Client
}

func NewService(client inferenceclient.Client) *Service {
	return &Service{client: client}
}

func (s *Service) Detect(ctx context.Context, req *inferencev1.DetectRequest) (*inferencev1.DetectionResult, error) {
	return s.client.Detect(ctx, req)
}

func (s *Service) AnalyzeDocument(ctx context.Context, req *inferencev1.AnalyzeDocumentRequest) (inferenceclient.Stream, error) {
	return s.client.AnalyzeDocument(ctx, req)
}
