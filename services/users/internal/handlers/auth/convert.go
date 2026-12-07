package auth

import (
	"github.com/google/uuid"
	"google.golang.org/protobuf/types/known/timestamppb"

	authmodels "github.com/kunalPisolkar24/detectAI/services/users/internal/models/auth"
	"github.com/kunalPisolkar24/detectAI/services/users/internal/services"
	usageservice "github.com/kunalPisolkar24/detectAI/services/users/internal/services/usage"
	usersv1 "github.com/kunalPisolkar24/detectAI/services/users/proto/users"
)

func userProto(user authmodels.User) *usersv1.User {
	return &usersv1.User{
		Id:            user.ID.String(),
		Email:         user.Email,
		Name:          user.Name.String,
		FirstName:     user.FirstName.String,
		LastName:      user.LastName.String,
		Image:         user.Image.String,
		EmailVerified: user.EmailVerifiedAt.Valid,
		CreatedAt:     timestamppb.New(user.CreatedAt),
	}
}

func usageProto(view usageservice.View) *usersv1.Usage {
	return &usersv1.Usage{
		DailyCount: int32(view.DailyCount),
		TotalCount: view.TotalCount,
		Remaining:  int32(view.Remaining),
		DailyLimit: int32(view.DailyLimit),
		Premium:    view.Premium,
	}
}

func sessionProto(session authmodels.SessionSummary, currentID uuid.UUID) *usersv1.Session {
	ip := ""
	if session.IPAddress.IsValid() {
		ip = session.IPAddress.String()
	}
	return &usersv1.Session{
		Id:             session.ID.String(),
		CreatedAt:      timestamppb.New(session.CreatedAt),
		LastSeenAt:     timestamppb.New(session.LastSeenAt),
		ExpiresAt:      timestamppb.New(session.ExpiresAt),
		IpAddress:      ip,
		Browser:        session.Browser,
		BrowserVersion: session.BrowserVersion,
		Os:             session.OS,
		DeviceType:     session.DeviceType,
		CountryCode:    session.CountryCode,
		City:           session.City,
		Current:        session.ID == currentID,
	}
}

func authSessionProto(session services.AuthSession) *usersv1.AuthSession {
	return &usersv1.AuthSession{
		SessionId: session.SessionID.String(),
		User:      userProto(session.User),
	}
}

func accessTokenProto(token services.AccessToken) *usersv1.AccessToken {
	return &usersv1.AccessToken{
		AccessToken: token.Value,
		ExpiresIn:   int64(token.ExpiresIn.Seconds()),
	}
}
