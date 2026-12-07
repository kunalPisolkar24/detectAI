// Package chats is the outbound client for the chats service, spoken to
// over HTTP/2 with the Connect protocol.
package chats

import (
	"context"
	"errors"
	"time"

	"connectrpc.com/connect"
	"google.golang.org/protobuf/types/known/emptypb"

	"github.com/kunalPisolkar24/detectAI/services/users/internal/platform/client/httptransport"
	chatv1 "github.com/kunalPisolkar24/detectAI/services/users/proto/chats"
	"github.com/kunalPisolkar24/detectAI/services/users/proto/chats/chatv1connect"
)

const (
	apiKeyHeader = "x-api-key"
	userIDHeader = "x-user-id"
)

type Client interface {
	CreateChat(ctx context.Context, userID string, req *chatv1.CreateChatRequest) (*chatv1.Chat, error)
	GetChat(ctx context.Context, userID string, req *chatv1.GetChatRequest) (*chatv1.Chat, error)
	ListChats(ctx context.Context, userID string, req *chatv1.ListChatsRequest) (*chatv1.ListChatsResponse, error)
	RenameChat(ctx context.Context, userID string, req *chatv1.RenameChatRequest) (*chatv1.ChatSummary, error)
	DeleteChat(ctx context.Context, userID string, req *chatv1.DeleteChatRequest) (*emptypb.Empty, error)
	SaveUserMessage(ctx context.Context, userID string, req *chatv1.SaveUserMessageRequest) (*chatv1.Message, error)
	SaveAnalysisMessage(ctx context.Context, userID string, req *chatv1.SaveAnalysisMessageRequest) (*chatv1.Message, error)
	GetChatHistory(ctx context.Context, userID string, req *chatv1.GetChatHistoryRequest) (*chatv1.GetChatHistoryResponse, error)
}

type client struct {
	rpc     chatv1connect.ChatServiceClient
	apiKey  string
	timeout time.Duration
}

func New(baseURL, apiKey string, timeout time.Duration) (Client, error) {
	httpClient, err := httptransport.NewClient(baseURL)
	if err != nil {
		return nil, err
	}
	return &client{
		rpc:     chatv1connect.NewChatServiceClient(httpClient, baseURL),
		apiKey:  apiKey,
		timeout: timeout,
	}, nil
}

func (c *client) callContext(ctx context.Context) (context.Context, context.CancelFunc) {
	if c.timeout <= 0 {
		return ctx, func() {}
	}
	return context.WithTimeout(ctx, c.timeout)
}

func (c *client) CreateChat(ctx context.Context, userID string, req *chatv1.CreateChatRequest) (*chatv1.Chat, error) {
	ctx, cancel := c.callContext(ctx)
	defer cancel()
	connectReq := connect.NewRequest(req)
	connectReq.Header().Set(apiKeyHeader, c.apiKey)
	connectReq.Header().Set(userIDHeader, userID)
	resp, err := c.rpc.CreateChat(ctx, connectReq)
	if err != nil {
		return nil, err
	}
	return resp.Msg, nil
}

func (c *client) GetChat(ctx context.Context, userID string, req *chatv1.GetChatRequest) (*chatv1.Chat, error) {
	ctx, cancel := c.callContext(ctx)
	defer cancel()
	connectReq := connect.NewRequest(req)
	connectReq.Header().Set(apiKeyHeader, c.apiKey)
	connectReq.Header().Set(userIDHeader, userID)
	resp, err := c.rpc.GetChat(ctx, connectReq)
	if err != nil {
		return nil, err
	}
	return resp.Msg, nil
}

func (c *client) ListChats(ctx context.Context, userID string, req *chatv1.ListChatsRequest) (*chatv1.ListChatsResponse, error) {
	ctx, cancel := c.callContext(ctx)
	defer cancel()
	connectReq := connect.NewRequest(req)
	connectReq.Header().Set(apiKeyHeader, c.apiKey)
	connectReq.Header().Set(userIDHeader, userID)
	resp, err := c.rpc.ListChats(ctx, connectReq)
	if err != nil {
		return nil, err
	}
	return resp.Msg, nil
}

func (c *client) RenameChat(ctx context.Context, userID string, req *chatv1.RenameChatRequest) (*chatv1.ChatSummary, error) {
	ctx, cancel := c.callContext(ctx)
	defer cancel()
	connectReq := connect.NewRequest(req)
	connectReq.Header().Set(apiKeyHeader, c.apiKey)
	connectReq.Header().Set(userIDHeader, userID)
	resp, err := c.rpc.RenameChat(ctx, connectReq)
	if err != nil {
		return nil, err
	}
	return resp.Msg, nil
}

func (c *client) DeleteChat(ctx context.Context, userID string, req *chatv1.DeleteChatRequest) (*emptypb.Empty, error) {
	ctx, cancel := c.callContext(ctx)
	defer cancel()
	connectReq := connect.NewRequest(req)
	connectReq.Header().Set(apiKeyHeader, c.apiKey)
	connectReq.Header().Set(userIDHeader, userID)
	resp, err := c.rpc.DeleteChat(ctx, connectReq)
	if err != nil {
		return nil, err
	}
	return resp.Msg, nil
}

func (c *client) SaveUserMessage(ctx context.Context, userID string, req *chatv1.SaveUserMessageRequest) (*chatv1.Message, error) {
	ctx, cancel := c.callContext(ctx)
	defer cancel()
	connectReq := connect.NewRequest(req)
	connectReq.Header().Set(apiKeyHeader, c.apiKey)
	connectReq.Header().Set(userIDHeader, userID)
	resp, err := c.rpc.SaveUserMessage(ctx, connectReq)
	if err != nil {
		return nil, err
	}
	return resp.Msg, nil
}

func (c *client) SaveAnalysisMessage(ctx context.Context, userID string, req *chatv1.SaveAnalysisMessageRequest) (*chatv1.Message, error) {
	ctx, cancel := c.callContext(ctx)
	defer cancel()
	connectReq := connect.NewRequest(req)
	connectReq.Header().Set(apiKeyHeader, c.apiKey)
	connectReq.Header().Set(userIDHeader, userID)
	resp, err := c.rpc.SaveAnalysisMessage(ctx, connectReq)
	if err != nil {
		return nil, err
	}
	return resp.Msg, nil
}

func (c *client) GetChatHistory(ctx context.Context, userID string, req *chatv1.GetChatHistoryRequest) (*chatv1.GetChatHistoryResponse, error) {
	ctx, cancel := c.callContext(ctx)
	defer cancel()
	connectReq := connect.NewRequest(req)
	connectReq.Header().Set(apiKeyHeader, c.apiKey)
	connectReq.Header().Set(userIDHeader, userID)
	resp, err := c.rpc.GetChatHistory(ctx, connectReq)
	if err != nil {
		return nil, err
	}
	return resp.Msg, nil
}

var errNotConfigured = errors.New("chats client not configured")

func unavailable() error {
	return connect.NewError(connect.CodeUnavailable, errNotConfigured)
}

// Null is the client installed when no chats URL is configured.
type Null struct{}

func (Null) CreateChat(context.Context, string, *chatv1.CreateChatRequest) (*chatv1.Chat, error) {
	return nil, unavailable()
}

func (Null) GetChat(context.Context, string, *chatv1.GetChatRequest) (*chatv1.Chat, error) {
	return nil, unavailable()
}

func (Null) ListChats(context.Context, string, *chatv1.ListChatsRequest) (*chatv1.ListChatsResponse, error) {
	return nil, unavailable()
}

func (Null) RenameChat(context.Context, string, *chatv1.RenameChatRequest) (*chatv1.ChatSummary, error) {
	return nil, unavailable()
}

func (Null) DeleteChat(context.Context, string, *chatv1.DeleteChatRequest) (*emptypb.Empty, error) {
	return nil, unavailable()
}

func (Null) SaveUserMessage(context.Context, string, *chatv1.SaveUserMessageRequest) (*chatv1.Message, error) {
	return nil, unavailable()
}

func (Null) SaveAnalysisMessage(context.Context, string, *chatv1.SaveAnalysisMessageRequest) (*chatv1.Message, error) {
	return nil, unavailable()
}

func (Null) GetChatHistory(context.Context, string, *chatv1.GetChatHistoryRequest) (*chatv1.GetChatHistoryResponse, error) {
	return nil, unavailable()
}
