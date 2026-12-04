package handlers

import (
	"context"

	connectrpc "connectrpc.com/connect"

	"github.com/kunalPisolkar24/detectAI/services/users/internal/client/device"
	"github.com/kunalPisolkar24/detectAI/services/users/internal/models"
)

type clientInfoContextKey struct{}

func ClientInfoFrom(ctx context.Context) models.ClientInfo {
	info, _ := ctx.Value(clientInfoContextKey{}).(models.ClientInfo)
	return info
}

func NewClientInfoInterceptor() connectrpc.UnaryInterceptorFunc {
	return func(next connectrpc.UnaryFunc) connectrpc.UnaryFunc {
		return func(ctx context.Context, req connectrpc.AnyRequest) (connectrpc.AnyResponse, error) {
			raw := req.Header().Get("X-Client-User-Agent")
			if raw == "" {
				raw = req.Header().Get("User-Agent")
			}
			parsed := device.Describe(raw)
			info := models.ClientInfo{
				IPAddress:      parseClientIP(req),
				UserAgent:      raw,
				Browser:        parsed.Browser,
				BrowserVersion: parsed.Version,
				OS:             parsed.OS,
				DeviceType:     parsed.DeviceType,
			}
			return next(context.WithValue(ctx, clientInfoContextKey{}, info), req)
		}
	}
}
