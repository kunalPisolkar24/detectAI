// Package inference is the outbound client for the inference service,
// spoken to over HTTP/2 with the native gRPC protocol.
package inference

import (
	"context"
	"errors"
	"io"
	"time"

	"connectrpc.com/connect"

	"github.com/kunalPisolkar24/detectAI/services/users/internal/platform/client/httptransport"
	inferencev1 "github.com/kunalPisolkar24/detectAI/services/users/proto/inference"
	"github.com/kunalPisolkar24/detectAI/services/users/proto/inference/inferencev1connect"
)

const apiKeyHeader = "x-api-key"

type Client interface {
	Detect(ctx context.Context, req *inferencev1.DetectRequest) (*inferencev1.DetectionResult, error)
	AnalyzeDocument(ctx context.Context, req *inferencev1.AnalyzeDocumentRequest) (Stream, error)
}

type Stream interface {
	Recv() (*inferencev1.AnalyzeDocumentEvent, error)
	Close() error
}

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

type streamAdapter struct {
	inner *connect.ServerStreamForClient[inferencev1.AnalyzeDocumentEvent]
}

func (s *streamAdapter) Recv() (*inferencev1.AnalyzeDocumentEvent, error) {
	if s.inner.Receive() {
		return s.inner.Msg(), nil
	}
	if err := s.inner.Err(); err != nil {
		return nil, err
	}
	return nil, io.EOF
}

func (s *streamAdapter) Close() error { return s.inner.Close() }

var errNotConfigured = errors.New("inference client not configured")

func unavailable() error {
	return connect.NewError(connect.CodeUnavailable, errNotConfigured)
}

// Null is the client installed when no inference URL is configured.
type Null struct{}

func (Null) Detect(context.Context, *inferencev1.DetectRequest) (*inferencev1.DetectionResult, error) {
	return nil, unavailable()
}

func (Null) AnalyzeDocument(context.Context, *inferencev1.AnalyzeDocumentRequest) (Stream, error) {
	return nil, unavailable()
}
