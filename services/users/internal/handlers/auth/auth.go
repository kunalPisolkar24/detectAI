// Package auth implements the auth and user Connect service surfaces.
package auth

import (
	"context"
	"errors"
	"github.com/kunalPisolkar24/detectAI/services/users/internal/handlers/apierrors"
	authintercept "github.com/kunalPisolkar24/detectAI/services/users/internal/handlers/interceptors/auth"
	client "github.com/kunalPisolkar24/detectAI/services/users/internal/handlers/interceptors/client"

	"connectrpc.com/connect"

	authmodels "github.com/kunalPisolkar24/detectAI/services/users/internal/models/auth"
	authsvc "github.com/kunalPisolkar24/detectAI/services/users/internal/services/auth"
	usersv1 "github.com/kunalPisolkar24/detectAI/services/users/proto/users"
	"github.com/kunalPisolkar24/detectAI/services/users/proto/users/usersv1connect"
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
		return nil, apierrors.Unimplemented()
	}
	msg := req.Msg
	session, err := a.auth.Register(ctx, msg.GetEmail(), msg.GetPassword(), msg.GetFirstName(), msg.GetLastName(), client.ClientInfoFrom(ctx))
	if err != nil {
		return nil, apierrors.ConnectError(err)
	}
	return connect.NewResponse(authSessionProto(session)), nil
}

func (a *Auth) Login(ctx context.Context, req *connect.Request[usersv1.LoginRequest]) (*connect.Response[usersv1.AuthSession], error) {
	if a.auth == nil {
		return nil, apierrors.Unimplemented()
	}
	session, err := a.auth.Login(ctx, req.Msg.GetEmail(), req.Msg.GetPassword(), client.ClientInfoFrom(ctx))
	if err != nil {
		return nil, apierrors.ConnectError(err)
	}
	return connect.NewResponse(authSessionProto(session)), nil
}

func (a *Auth) Refresh(ctx context.Context, req *connect.Request[usersv1.RefreshRequest]) (*connect.Response[usersv1.AccessToken], error) {
	if a.auth == nil {
		return nil, apierrors.Unimplemented()
	}
	id, err := authintercept.SessionID(req.Header())
	if err != nil {
		return nil, err
	}
	token, err := a.auth.Refresh(ctx, id)
	if err != nil {
		return nil, apierrors.ConnectError(err)
	}
	return connect.NewResponse(accessTokenProto(token)), nil
}

func (a *Auth) OAuthSignIn(ctx context.Context, req *connect.Request[usersv1.OAuthSignInRequest]) (*connect.Response[usersv1.AuthSession], error) {
	if a.oauth == nil {
		return nil, apierrors.Unimplemented()
	}

	provider, credential, err := oauthInput(req.Msg)
	if err != nil {
		return nil, err
	}
	session, err := a.oauth.SignIn(ctx, provider, credential, client.ClientInfoFrom(ctx))
	if err != nil {
		return nil, apierrors.ConnectError(err)
	}
	return connect.NewResponse(authSessionProto(session)), nil
}

func oauthInput(req *usersv1.OAuthSignInRequest) (authmodels.Provider, string, error) {
	invalid := connect.NewError(connect.CodeInvalidArgument, errors.New("invalid argument"))
	if req == nil {
		return "", "", invalid
	}
	switch req.GetProvider() {
	case usersv1.OAuthProvider_OAUTH_PROVIDER_GOOGLE:
		if token := req.GetIdToken(); token != "" {
			return authmodels.ProviderGoogle, token, nil
		}
	case usersv1.OAuthProvider_OAUTH_PROVIDER_GITHUB:
		if token := req.GetAccessToken(); token != "" {
			return authmodels.ProviderGitHub, token, nil
		}
	}
	return "", "", invalid
}
