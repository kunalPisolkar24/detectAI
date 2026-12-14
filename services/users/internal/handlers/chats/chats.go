package chats

import (
	"context"

	"connectrpc.com/connect"
	"google.golang.org/protobuf/types/known/emptypb"

	"github.com/google/uuid"

	"github.com/kunalPisolkar24/detectAI/services/users/internal/handlers/apierrors"
	authintercept "github.com/kunalPisolkar24/detectAI/services/users/internal/handlers/interceptors/auth"
	chatsservice "github.com/kunalPisolkar24/detectAI/services/users/internal/services/chats"
	chatv1 "github.com/kunalPisolkar24/detectAI/services/users/proto/chats"
	chatsconnect "github.com/kunalPisolkar24/detectAI/services/users/proto/users/chats/usersv1connect"
)

type Chat struct {
	chats *chatsservice.Service
}

var _ chatsconnect.ChatServiceHandler = (*Chat)(nil)

func NewChat(chats *chatsservice.Service) *Chat {
	return &Chat{chats: chats}
}

func (c *Chat) owner(ctx context.Context) (uuid.UUID, error) {
	if c.chats == nil {
		return uuid.Nil, apierrors.Unimplemented()
	}
	userID, ok := authintercept.UserIDFrom(ctx)
	if !ok {
		return uuid.Nil, apierrors.Unauthenticated()
	}
	return userID, nil
}

func (c *Chat) CreateChat(ctx context.Context, req *connect.Request[chatv1.CreateChatRequest]) (*connect.Response[chatv1.Chat], error) {
	userID, err := c.owner(ctx)
	if err != nil {
		return nil, err
	}
	chat, err := c.chats.CreateChat(ctx, userID, req.Msg)
	if err != nil {
		return nil, apierrors.Downstream(err)
	}
	return connect.NewResponse(chat), nil
}

func (c *Chat) GetChat(ctx context.Context, req *connect.Request[chatv1.GetChatRequest]) (*connect.Response[chatv1.Chat], error) {
	userID, err := c.owner(ctx)
	if err != nil {
		return nil, err
	}
	chat, err := c.chats.GetChat(ctx, userID, req.Msg)
	if err != nil {
		return nil, apierrors.Downstream(err)
	}
	return connect.NewResponse(chat), nil
}

func (c *Chat) ListChats(ctx context.Context, req *connect.Request[chatv1.ListChatsRequest]) (*connect.Response[chatv1.ListChatsResponse], error) {
	userID, err := c.owner(ctx)
	if err != nil {
		return nil, err
	}
	resp, err := c.chats.ListChats(ctx, userID, req.Msg)
	if err != nil {
		return nil, apierrors.Downstream(err)
	}
	return connect.NewResponse(resp), nil
}

func (c *Chat) RenameChat(ctx context.Context, req *connect.Request[chatv1.RenameChatRequest]) (*connect.Response[chatv1.ChatSummary], error) {
	userID, err := c.owner(ctx)
	if err != nil {
		return nil, err
	}
	summary, err := c.chats.RenameChat(ctx, userID, req.Msg)
	if err != nil {
		return nil, apierrors.Downstream(err)
	}
	return connect.NewResponse(summary), nil
}

func (c *Chat) DeleteChat(ctx context.Context, req *connect.Request[chatv1.DeleteChatRequest]) (*connect.Response[emptypb.Empty], error) {
	userID, err := c.owner(ctx)
	if err != nil {
		return nil, err
	}
	if _, err := c.chats.DeleteChat(ctx, userID, req.Msg); err != nil {
		return nil, apierrors.Downstream(err)
	}
	return connect.NewResponse(&emptypb.Empty{}), nil
}

func (c *Chat) SaveUserMessage(ctx context.Context, req *connect.Request[chatv1.SaveUserMessageRequest]) (*connect.Response[chatv1.Message], error) {
	userID, err := c.owner(ctx)
	if err != nil {
		return nil, err
	}
	message, err := c.chats.SaveUserMessage(ctx, userID, req.Msg)
	if err != nil {
		return nil, apierrors.Downstream(err)
	}
	return connect.NewResponse(message), nil
}

func (c *Chat) SaveAnalysisMessage(ctx context.Context, req *connect.Request[chatv1.SaveAnalysisMessageRequest]) (*connect.Response[chatv1.Message], error) {
	userID, err := c.owner(ctx)
	if err != nil {
		return nil, err
	}
	message, err := c.chats.SaveAnalysisMessage(ctx, userID, req.Msg)
	if err != nil {
		return nil, apierrors.Downstream(err)
	}
	return connect.NewResponse(message), nil
}

func (c *Chat) GetChatHistory(ctx context.Context, req *connect.Request[chatv1.GetChatHistoryRequest]) (*connect.Response[chatv1.GetChatHistoryResponse], error) {
	userID, err := c.owner(ctx)
	if err != nil {
		return nil, err
	}
	resp, err := c.chats.GetChatHistory(ctx, userID, req.Msg)
	if err != nil {
		return nil, apierrors.Downstream(err)
	}
	return connect.NewResponse(resp), nil
}
