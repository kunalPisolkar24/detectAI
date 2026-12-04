// Package handlers implements the Connect service surfaces.
package handlers

import (
	"context"
	"errors"

	"connectrpc.com/connect"

	"github.com/kunalPisolkar24/detectAI/services/users/internal/models"
	authsvc "github.com/kunalPisolkar24/detectAI/services/users/internal/services/auth"
	usersv1 "github.com/kunalPisolkar24/detectAI/services/users/proto"
	"github.com/kunalPisolkar24/detectAI/services/users/proto/usersv1connect"
)

type Auth struct {
	auth  *authsvc.AuthService
	oauth *authsvc.OAuthService
}

var _ usersv1connect.AuthServiceHandler = (*Auth)(nil)

func NewAuth(auth *authsvc.AuthService, oauth *authsvc.OAuthService) *Auth {
	return &Auth{auth: auth, oauth: oauth}
}

func (a *Auth) Register(ctx context.Context, req *connect.Request[usersv1.RegisterRequest]) (*connect.Response[usersv1.AuthSession], error) {
	if a.auth == nil {
		return nil, unimplemented()
	}
	msg := req.Msg
	session, err := a.auth.Register(ctx, msg.GetEmail(), msg.GetPassword(), msg.GetFirstName(), msg.GetLastName(), ClientInfoFrom(ctx))
	if err != nil {
		return nil, connectError(err)
	}
	return connect.NewResponse(authSessionProto(session)), nil
}

func (a *Auth) Login(ctx context.Context, req *connect.Request[usersv1.LoginRequest]) (*connect.Response[usersv1.AuthSession], error) {
	if a.auth == nil {
		return nil, unimplemented()
	}
	session, err := a.auth.Login(ctx, req.Msg.GetEmail(), req.Msg.GetPassword(), ClientInfoFrom(ctx))
	if err != nil {
		return nil, connectError(err)
	}
	return connect.NewResponse(authSessionProto(session)), nil
}

func (a *Auth) Refresh(ctx context.Context, req *connect.Request[usersv1.RefreshRequest]) (*connect.Response[usersv1.AccessToken], error) {
	if a.auth == nil {
		return nil, unimplemented()
	}
	id, err := sessionID(req.Header())
	if err != nil {
		return nil, err
	}
	token, err := a.auth.Refresh(ctx, id)
	if err != nil {
		return nil, connectError(err)
	}
	return connect.NewResponse(accessTokenProto(token)), nil
}

func (a *Auth) OAuthSignIn(ctx context.Context, req *connect.Request[usersv1.OAuthSignInRequest]) (*connect.Response[usersv1.AuthSession], error) {
	if a.oauth == nil {
		return nil, unimplemented()
	}

	provider, credential, err := oauthInput(req.Msg)
	if err != nil {
		return nil, err
	}
	session, err := a.oauth.SignIn(ctx, provider, credential, ClientInfoFrom(ctx))
	if err != nil {
		return nil, connectError(err)
	}
	return connect.NewResponse(authSessionProto(session)), nil
}

func oauthInput(req *usersv1.OAuthSignInRequest) (models.Provider, string, error) {
	invalid := connect.NewError(connect.CodeInvalidArgument, errors.New("invalid argument"))
	if req == nil {
		return "", "", invalid
	}
	switch req.GetProvider() {
	case usersv1.OAuthProvider_OAUTH_PROVIDER_GOOGLE:
		if token := req.GetIdToken(); token != "" {
			return models.ProviderGoogle, token, nil
		}
	case usersv1.OAuthProvider_OAUTH_PROVIDER_GITHUB:
		if token := req.GetAccessToken(); token != "" {
			return models.ProviderGitHub, token, nil
		}
	}
	return "", "", invalid
}

func unimplemented() error {
	return connect.NewError(connect.CodeUnimplemented, errors.New("not implemented"))
}
