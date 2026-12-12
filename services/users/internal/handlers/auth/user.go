package auth

import (
	"context"
	"errors"
	"github.com/kunalPisolkar24/detectAI/services/users/internal/handlers/apierrors"
	authintercept "github.com/kunalPisolkar24/detectAI/services/users/internal/handlers/interceptors/auth"

	"connectrpc.com/connect"
	"github.com/google/uuid"
	"google.golang.org/protobuf/types/known/emptypb"

	authsvc "github.com/kunalPisolkar24/detectAI/services/users/internal/services/auth"
	usageservice "github.com/kunalPisolkar24/detectAI/services/users/internal/services/usage"
	usersv1 "github.com/kunalPisolkar24/detectAI/services/users/proto/users"
	"github.com/kunalPisolkar24/detectAI/services/users/proto/users/usersv1connect"
)

type User struct {
	users *authsvc.UserService
	usage *usageservice.Service
	oauth *authsvc.OAuthService
}

var _ usersv1connect.UserServiceHandler = (*User)(nil)

func NewUser(users *authsvc.UserService, usage *usageservice.Service, oauth *authsvc.OAuthService) *User {
	return &User{users: users, usage: usage, oauth: oauth}
}

func (u *User) GetUsage(ctx context.Context, req *connect.Request[usersv1.GetUsageRequest]) (*connect.Response[usersv1.Usage], error) {
	if u.usage == nil {
		return nil, apierrors.Unimplemented()
	}
	userID, ok := authintercept.UserIDFrom(ctx)
	if !ok {
		return nil, apierrors.Unauthenticated()
	}
	view, err := u.usage.Usage(ctx, userID)
	if err != nil {
		return nil, apierrors.ConnectError(err)
	}
	return connect.NewResponse(usageProto(view)), nil
}

func (u *User) GetMe(ctx context.Context, req *connect.Request[usersv1.GetMeRequest]) (*connect.Response[usersv1.User], error) {
	if u.users == nil {
		return nil, apierrors.Unimplemented()
	}
	userID, ok := authintercept.UserIDFrom(ctx)
	if !ok {
		return nil, apierrors.Unauthenticated()
	}
	user, err := u.users.GetMe(ctx, userID)
	if err != nil {
		return nil, apierrors.ConnectError(err)
	}
	return connect.NewResponse(userProto(user)), nil
}

func (u *User) Logout(ctx context.Context, req *connect.Request[usersv1.LogoutRequest]) (*connect.Response[emptypb.Empty], error) {
	if u.users == nil {
		return nil, apierrors.Unimplemented()
	}
	userID, ok := authintercept.UserIDFrom(ctx)
	if !ok {
		return nil, apierrors.Unauthenticated()
	}
	id, err := authintercept.SessionID(req.Header())
	if err != nil {
		return nil, err
	}
	if err := u.users.Logout(ctx, userID, id); err != nil {
		return nil, apierrors.ConnectError(err)
	}
	return connect.NewResponse(&emptypb.Empty{}), nil
}

func (u *User) LogoutAll(ctx context.Context, req *connect.Request[usersv1.LogoutAllRequest]) (*connect.Response[emptypb.Empty], error) {
	if u.users == nil {
		return nil, apierrors.Unimplemented()
	}
	userID, ok := authintercept.UserIDFrom(ctx)
	if !ok {
		return nil, apierrors.Unauthenticated()
	}
	if err := u.users.LogoutAll(ctx, userID); err != nil {
		return nil, apierrors.ConnectError(err)
	}
	return connect.NewResponse(&emptypb.Empty{}), nil
}

func (u *User) ListSessions(ctx context.Context, req *connect.Request[usersv1.ListSessionsRequest]) (*connect.Response[usersv1.ListSessionsResponse], error) {
	if u.users == nil {
		return nil, apierrors.Unimplemented()
	}
	userID, ok := authintercept.UserIDFrom(ctx)
	if !ok {
		return nil, apierrors.Unauthenticated()
	}
	currentID, _ := authintercept.SessionID(req.Header())
	sessions, err := u.users.ListSessions(ctx, userID, currentID)
	if err != nil {
		return nil, apierrors.ConnectError(err)
	}
	items := make([]*usersv1.Session, 0, len(sessions))
	for _, session := range sessions {
		items = append(items, sessionProto(session, currentID))
	}
	return connect.NewResponse(&usersv1.ListSessionsResponse{Sessions: items}), nil
}

func (u *User) RevokeSession(ctx context.Context, req *connect.Request[usersv1.RevokeSessionRequest]) (*connect.Response[emptypb.Empty], error) {
	if u.users == nil {
		return nil, apierrors.Unimplemented()
	}
	userID, ok := authintercept.UserIDFrom(ctx)
	if !ok {
		return nil, apierrors.Unauthenticated()
	}
	id, err := uuid.Parse(req.Msg.GetSessionId())
	if err != nil {
		return nil, connect.NewError(connect.CodeInvalidArgument, errors.New("invalid session id"))
	}
	if err := u.users.RevokeSession(ctx, userID, id); err != nil {
		return nil, apierrors.ConnectError(err)
	}
	return connect.NewResponse(&emptypb.Empty{}), nil
}

func (u *User) UpdateProfile(ctx context.Context, req *connect.Request[usersv1.UpdateProfileRequest]) (*connect.Response[usersv1.User], error) {
	if u.users == nil {
		return nil, apierrors.Unimplemented()
	}
	userID, ok := authintercept.UserIDFrom(ctx)
	if !ok {
		return nil, apierrors.Unauthenticated()
	}
	user, err := u.users.UpdateProfile(ctx, userID, req.Msg.GetFirstName(), req.Msg.GetLastName())
	if err != nil {
		return nil, apierrors.ConnectError(err)
	}
	return connect.NewResponse(userProto(user)), nil
}

func (u *User) ListLinkedAccounts(ctx context.Context, req *connect.Request[usersv1.ListLinkedAccountsRequest]) (*connect.Response[usersv1.ListLinkedAccountsResponse], error) {
	if u.oauth == nil {
		return nil, apierrors.Unimplemented()
	}
	userID, ok := authintercept.UserIDFrom(ctx)
	if !ok {
		return nil, apierrors.Unauthenticated()
	}
	linked, err := u.oauth.ListLinkedAccounts(ctx, userID)
	if err != nil {
		return nil, apierrors.ConnectError(err)
	}
	return connect.NewResponse(&usersv1.ListLinkedAccountsResponse{Accounts: linkedAccountsProto(linked)}), nil
}

func (u *User) LinkOAuthAccount(ctx context.Context, req *connect.Request[usersv1.LinkOAuthAccountRequest]) (*connect.Response[usersv1.ListLinkedAccountsResponse], error) {
	if u.oauth == nil {
		return nil, apierrors.Unimplemented()
	}
	userID, ok := authintercept.UserIDFrom(ctx)
	if !ok {
		return nil, apierrors.Unauthenticated()
	}
	provider, credential, err := oauthCredential(req.Msg.GetProvider(), req.Msg.GetIdToken(), req.Msg.GetAccessToken())
	if err != nil {
		return nil, err
	}
	linked, err := u.oauth.Link(ctx, userID, provider, credential)
	if err != nil {
		return nil, apierrors.ConnectError(err)
	}
	return connect.NewResponse(&usersv1.ListLinkedAccountsResponse{Accounts: linkedAccountsProto(linked)}), nil
}

func (u *User) Cleanup(ctx context.Context, req *connect.Request[usersv1.CleanupRequest]) (*connect.Response[usersv1.CleanupResponse], error) {
	if u.users == nil {
		return nil, apierrors.Unimplemented()
	}
	deleted, err := u.users.Cleanup(ctx, int(req.Msg.GetBatchLimit()))
	if err != nil {
		return nil, apierrors.ConnectError(err)
	}
	return connect.NewResponse(&usersv1.CleanupResponse{Deleted: int32(deleted)}), nil
}
