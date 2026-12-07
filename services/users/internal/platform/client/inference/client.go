package inference

import (
	"context"
	"time"

	"connectrpc.com/connect"

	"github.com/kunalPisolkar24/detectAI/services/users/internal/platform/client/httptransport"
	inferencev1 "github.com/kunalPisolkar24/detectAI/services/users/proto/inference"
	"github.com/kunalPisolkar24/detectAI/services/users/proto/inference/inferencev1connect"
)

const apiKeyHeader = "x-api-key"

type client struct {
	rpc     inferencev1connect.AIServiceClient
	apiKey  string
	timeout time.Duration
}

func New(baseURL, apiKey string, timeout time.Duration) (Client, error) {
	httpClient, err := httptransport.NewClient(baseURL)
	if err != nil {
		return nil, err
	}
	return &client{
		rpc:     inferencev1connect.NewAIServiceClient(httpClient, baseURL, connect.WithGRPC()),
		apiKey:  apiKey,
		timeout: timeout,
	}, nil
}

func (c *client) Detect(ctx context.Context, req *inferencev1.DetectRequest) (*inferencev1.DetectionResult, error) {
	if c.timeout > 0 {
		var cancel context.CancelFunc
		ctx, cancel = context.WithTimeout(ctx, c.timeout)
		defer cancel()
	}
	connectReq := connect.NewRequest(req)
	connectReq.Header().Set(apiKeyHeader, c.apiKey)
	resp, err := c.rpc.Detect(ctx, connectReq)
	if err != nil {
		return nil, err
	}
	return resp.Msg, nil
}

func (c *client) AnalyzeDocument(ctx context.Context, req *inferencev1.AnalyzeDocumentRequest) (Stream, error) {
	connectReq := connect.NewRequest(req)
	connectReq.Header().Set(apiKeyHeader, c.apiKey)
	stream, err := c.rpc.AnalyzeDocument(ctx, connectReq)
	if err != nil {
		return nil, err
	}
	return &streamAdapter{inner: stream}, nil
}
