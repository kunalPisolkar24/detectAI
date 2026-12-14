package inference

import (
	"context"
	"errors"
	"io"

	"connectrpc.com/connect"
	"github.com/google/uuid"

	"github.com/kunalPisolkar24/detectAI/services/users/internal/handlers/apierrors"
	authintercept "github.com/kunalPisolkar24/detectAI/services/users/internal/handlers/interceptors/auth"
	inferenceservice "github.com/kunalPisolkar24/detectAI/services/users/internal/services/inference"
	inferencev1 "github.com/kunalPisolkar24/detectAI/services/users/proto/inference"
	inferenceconnect "github.com/kunalPisolkar24/detectAI/services/users/proto/users/inference/usersv1connect"
)

type Inference struct {
	inference *inferenceservice.Service
}

var _ inferenceconnect.InferenceServiceHandler = (*Inference)(nil)

func NewInference(inference *inferenceservice.Service) *Inference {
	return &Inference{inference: inference}
}

func (i *Inference) authenticated(ctx context.Context) (uuid.UUID, error) {
	if i.inference == nil {
		return uuid.Nil, apierrors.Unimplemented()
	}
	userID, ok := authintercept.UserIDFrom(ctx)
	if !ok {
		return uuid.Nil, apierrors.Unauthenticated()
	}
	return userID, nil
}

func (i *Inference) Detect(ctx context.Context, req *connect.Request[inferencev1.DetectRequest]) (*connect.Response[inferencev1.DetectionResult], error) {
	userID, err := i.authenticated(ctx)
	if err != nil {
		return nil, err
	}
	result, err := i.inference.Detect(ctx, userID, req.Msg)
	if err != nil {
		return nil, apierrors.Downstream(err)
	}
	return connect.NewResponse(result), nil
}

func (i *Inference) AnalyzeDocument(ctx context.Context, req *connect.Request[inferencev1.AnalyzeDocumentRequest], stream *connect.ServerStream[inferencev1.AnalyzeDocumentEvent]) error {
	userID, err := i.authenticated(ctx)
	if err != nil {
		return err
	}
	downstream, err := i.inference.AnalyzeDocument(ctx, userID, req.Msg)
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
