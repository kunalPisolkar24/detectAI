package inference

import (
	"context"
	"errors"
	"io"

	"connectrpc.com/connect"

	"github.com/kunalPisolkar24/detectAI/services/users/internal/handlers/apierrors"
	authintercept "github.com/kunalPisolkar24/detectAI/services/users/internal/handlers/interceptors/auth"
	inferenceservice "github.com/kunalPisolkar24/detectAI/services/users/internal/services/inference"
	inferencev1 "github.com/kunalPisolkar24/detectAI/services/users/proto/inference"
	"github.com/kunalPisolkar24/detectAI/services/users/proto/users/usersv1connect"
)

type Inference struct {
	inference *inferenceservice.Service
}

var _ usersv1connect.InferenceServiceHandler = (*Inference)(nil)

func NewInference(inference *inferenceservice.Service) *Inference {
	return &Inference{inference: inference}
}

func (i *Inference) authenticated(ctx context.Context) error {
	if i.inference == nil {
		return apierrors.Unimplemented()
	}
	if _, ok := authintercept.UserIDFrom(ctx); !ok {
		return apierrors.Unauthenticated()
	}
	return nil
}

func (i *Inference) Detect(ctx context.Context, req *connect.Request[inferencev1.DetectRequest]) (*connect.Response[inferencev1.DetectionResult], error) {
	if err := i.authenticated(ctx); err != nil {
		return nil, err
	}
	result, err := i.inference.Detect(ctx, req.Msg)
	if err != nil {
		return nil, apierrors.Downstream(err)
	}
	return connect.NewResponse(result), nil
}

func (i *Inference) AnalyzeDocument(ctx context.Context, req *connect.Request[inferencev1.AnalyzeDocumentRequest], stream *connect.ServerStream[inferencev1.AnalyzeDocumentEvent]) error {
	if err := i.authenticated(ctx); err != nil {
		return err
	}
	downstream, err := i.inference.AnalyzeDocument(ctx, req.Msg)
	if err != nil {
		return apierrors.Downstream(err)
	}
	defer downstream.Close()

	for {
		event, err := downstream.Recv()
		if errors.Is(err, io.EOF) {
			return nil
		}
		if err != nil {
			return apierrors.Downstream(err)
		}
		if err := stream.Send(event); err != nil {
			return err
		}
	}
}
