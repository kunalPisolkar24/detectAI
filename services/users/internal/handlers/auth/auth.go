// Package auth implements the auth and user Connect service surfaces.
package auth

import (
	"context"
	"errors"
	"github.com/kunalPisolkar24/detectAI/services/users/internal/handlers/apierrors"
	client "github.com/kunalPisolkar24/detectAI/services/users/internal/handlers/interceptors/client"

	"connectrpc.com/connect"

	authmodels "github.com/kunalPisolkar24/detectAI/services/users/internal/models/auth"
	authsvc "github.com/kunalPisolkar24/detectAI/services/users/internal/services/auth"
	authv1 "github.com/kunalPisolkar24/detectAI/services/users/proto/users/auth"
	authconnect "github.com/kunalPisolkar24/detectAI/services/users/proto/users/auth/usersv1connect"
	userv1 "github.com/kunalPisolkar24/detectAI/services/users/proto/users/user"
)

type Auth struct {
	auth  *authsvc.AuthService
	oauth *authsvc.OAuthService
}

var _ authconnect.AuthServiceHandler = (*Auth)(nil)

func NewAuth(auth *authsvc.AuthService, oauth *authsvc.OAuthService) *Auth {
	return &Auth{auth: auth, oauth: oauth}
}

func (a *Auth) Register(ctx context.Context, req *connect.Request[authv1.RegisterRequest]) (*connect.Response[authv1.AuthSession], error) {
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

func (a *Auth) Login(ctx context.Context, req *connect.Request[authv1.LoginRequest]) (*connect.Response[authv1.AuthSession], error) {
	if a.auth == nil {
		return nil, apierrors.Unimplemented()
	}
	session, err := a.auth.Login(ctx, req.Msg.GetEmail(), req.Msg.GetPassword(), client.ClientInfoFrom(ctx))
	if err != nil {
		return nil, apierrors.ConnectError(err)
	}
	return connect.NewResponse(authSessionProto(session)), nil
}

func (a *Auth) OAuthSignIn(ctx context.Context, req *connect.Request[userv1.OAuthSignInRequest]) (*connect.Response[authv1.AuthSession], error) {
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

func oauthInput(req *userv1.OAuthSignInRequest) (authmodels.Provider, string, error) {
	if req == nil {
		return "", "", connect.NewError(connect.CodeInvalidArgument, errors.New("invalid argument"))
	}
	return oauthCredential(req.GetProvider(), req.GetIdToken(), req.GetAccessToken())
}

func oauthCredential(provider userv1.OAuthProvider, idToken, accessToken string) (authmodels.Provider, string, error) {
	switch provider {
	case userv1.OAuthProvider_OAUTH_PROVIDER_GOOGLE:
		if idToken != "" {
			return authmodels.ProviderGoogle, idToken, nil
		}
	case userv1.OAuthProvider_OAUTH_PROVIDER_GITHUB:
		if accessToken != "" {
			return authmodels.ProviderGitHub, accessToken, nil
		}
	}
	return "", "", connect.NewError(connect.CodeInvalidArgument, errors.New("invalid argument"))
}
