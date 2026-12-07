package auth

import (
	"context"
	"crypto/subtle"
	"errors"

	"connectrpc.com/connect"
)

const apiKeyHeader = "x-api-key"

// NewAPIKeyInterceptor authenticates the caller before any user token,
// datastore, or limiter work happens.
func NewAPIKeyInterceptor(apiKey string) connect.UnaryInterceptorFunc {
	return func(next connect.UnaryFunc) connect.UnaryFunc {
		return func(ctx context.Context, req connect.AnyRequest) (connect.AnyResponse, error) {
			if !credentialMatches(apiKey, req.Header().Get(apiKeyHeader)) {
				return nil, connect.NewError(connect.CodeUnauthenticated, errors.New("invalid or missing API key"))
			}
			return next(ctx, req)
		}
	}
}

type streamingInterceptorFunc func(next connect.StreamingHandlerFunc) connect.StreamingHandlerFunc

func (f streamingInterceptorFunc) WrapUnary(next connect.UnaryFunc) connect.UnaryFunc {
	return next
}

func (f streamingInterceptorFunc) WrapStreamingClient(next connect.StreamingClientFunc) connect.StreamingClientFunc {
	return next
}

func (f streamingInterceptorFunc) WrapStreamingHandler(next connect.StreamingHandlerFunc) connect.StreamingHandlerFunc {
	return f(next)
}

// NewAPIKeyStreamingInterceptor is the streaming counterpart of
// NewAPIKeyInterceptor; unary interceptors do not see streaming calls.
func NewAPIKeyStreamingInterceptor(apiKey string) connect.Interceptor {
	return streamingInterceptorFunc(func(next connect.StreamingHandlerFunc) connect.StreamingHandlerFunc {
		return func(ctx context.Context, conn connect.StreamingHandlerConn) error {
			if !credentialMatches(apiKey, conn.RequestHeader().Get(apiKeyHeader)) {
				return connect.NewError(connect.CodeUnauthenticated, errors.New("invalid or missing API key"))
			}
			return next(ctx, conn)
		}
	})
}

// Compares the presented key in constant time; a missing key is a mismatch.
func credentialMatches(expected, candidate string) bool {
	if candidate == "" {
		return false
	}
	return subtle.ConstantTimeCompare([]byte(expected), []byte(candidate)) == 1
}
