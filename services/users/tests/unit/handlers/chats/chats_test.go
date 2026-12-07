package chats_test

import (
	"context"
	"errors"
	"github.com/kunalPisolkar24/detectAI/services/users/internal/platform/observability"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"connectrpc.com/connect"
	"github.com/google/uuid"
	"google.golang.org/protobuf/types/known/emptypb"

	chathandlers "github.com/kunalPisolkar24/detectAI/services/users/internal/handlers/chats"
	"github.com/kunalPisolkar24/detectAI/services/users/internal/handlers/interceptors/auth"
	"github.com/kunalPisolkar24/detectAI/services/users/internal/models"
	authmodels "github.com/kunalPisolkar24/detectAI/services/users/internal/models/auth"
	chatsservice "github.com/kunalPisolkar24/detectAI/services/users/internal/services/chats"
	chatv1 "github.com/kunalPisolkar24/detectAI/services/users/proto/chats"
	"github.com/kunalPisolkar24/detectAI/services/users/proto/users/usersv1connect"
)

const testAPIKey = "users-inbound-key-16"

var (
	testUserID    = uuid.MustParse("11111111-1111-1111-1111-111111111111")
	testSessionID = uuid.MustParse("22222222-2222-2222-2222-222222222222")
)

type fakeSessions struct{}

func (fakeSessions) GetSessionByID(_ context.Context, id uuid.UUID) (authmodels.SessionLookup, error) {
	if id != testSessionID {
		return authmodels.SessionLookup{}, models.ErrNotFound
	}
	return authmodels.SessionLookup{Session: authmodels.Session{UserID: testUserID, ExpiresAt: time.Now().Add(time.Hour)}}, nil
}

type fakeChatsClient struct{}

func (fakeChatsClient) CreateChat(context.Context, string, *chatv1.CreateChatRequest) (*chatv1.Chat, error) {
	return &chatv1.Chat{Id: "chat-1", Title: "hello"}, nil
}

func (fakeChatsClient) GetChat(context.Context, string, *chatv1.GetChatRequest) (*chatv1.Chat, error) {
	return nil, connect.NewError(connect.CodeNotFound, errors.New("chat not found"))
}

func (fakeChatsClient) ListChats(context.Context, string, *chatv1.ListChatsRequest) (*chatv1.ListChatsResponse, error) {
	return nil, connect.NewError(connect.CodeUnimplemented, errors.New("unused"))
}

func (fakeChatsClient) RenameChat(context.Context, string, *chatv1.RenameChatRequest) (*chatv1.ChatSummary, error) {
	return nil, connect.NewError(connect.CodeUnimplemented, errors.New("unused"))
}

func (fakeChatsClient) DeleteChat(context.Context, string, *chatv1.DeleteChatRequest) (*emptypb.Empty, error) {
	return nil, connect.NewError(connect.CodeUnimplemented, errors.New("unused"))
}

func (fakeChatsClient) SaveUserMessage(context.Context, string, *chatv1.SaveUserMessageRequest) (*chatv1.Message, error) {
	return nil, connect.NewError(connect.CodeUnimplemented, errors.New("unused"))
}

func (fakeChatsClient) SaveAnalysisMessage(context.Context, string, *chatv1.SaveAnalysisMessageRequest) (*chatv1.Message, error) {
	return nil, connect.NewError(connect.CodeUnimplemented, errors.New("unused"))
}

func (fakeChatsClient) GetChatHistory(context.Context, string, *chatv1.GetChatHistoryRequest) (*chatv1.GetChatHistoryResponse, error) {
	return nil, connect.NewError(connect.CodeUnimplemented, errors.New("unused"))
}

func newClient(t *testing.T) usersv1connect.ChatServiceClient {
	t.Helper()
	handler := chathandlers.NewChat(chatsservice.NewService(fakeChatsClient{}))
	interceptors := connect.WithInterceptors(
		auth.NewAPIKeyInterceptor(testAPIKey, observability.NullTelemetry{}),
		auth.NewUserAuthInterceptor(fakeSessions{}, observability.NullTelemetry{}),
	)
	path, h := usersv1connect.NewChatServiceHandler(handler, interceptors)
	mux := http.NewServeMux()
	mux.Handle(path, h)
	srv := httptest.NewServer(mux)
	t.Cleanup(srv.Close)
	return usersv1connect.NewChatServiceClient(srv.Client(), srv.URL)
}

func createRequest(apiKey string, sessionID uuid.UUID) *connect.Request[chatv1.CreateChatRequest] {
	req := connect.NewRequest(&chatv1.CreateChatRequest{InitialMessage: "hello"})
	if apiKey != "" {
		req.Header().Set("x-api-key", apiKey)
	}
	if sessionID != uuid.Nil {
		req.Header().Set("X-Session-Id", sessionID.String())
	}
	return req
}

func TestChatHandlerRequiresAuthAndPreservesDownstreamCodes(t *testing.T) {
	client := newClient(t)
	ctx := context.Background()

	resp, err := client.CreateChat(ctx, createRequest(testAPIKey, testSessionID))
	if err != nil {
		t.Fatalf("CreateChat: %v", err)
	}
	if resp.Msg.GetId() != "chat-1" {
		t.Fatalf("unexpected chat: %+v", resp.Msg)
	}

	if _, err := client.CreateChat(ctx, createRequest(testAPIKey, uuid.Nil)); connect.CodeOf(err) != connect.CodeUnauthenticated {
		t.Fatalf("missing session error = %v, want unauthenticated", err)
	}
	if _, err := client.CreateChat(ctx, createRequest("wrong-key-0123456789", testSessionID)); connect.CodeOf(err) != connect.CodeUnauthenticated {
		t.Fatalf("wrong api key error = %v, want unauthenticated", err)
	}

	getReq := connect.NewRequest(&chatv1.GetChatRequest{ChatId: "chat-1"})
	getReq.Header().Set("x-api-key", testAPIKey)
	getReq.Header().Set("X-Session-Id", testSessionID.String())
	if _, err := client.GetChat(ctx, getReq); connect.CodeOf(err) != connect.CodeNotFound {
		t.Fatalf("GetChat error = %v, want not_found preserved", err)
	}
}
