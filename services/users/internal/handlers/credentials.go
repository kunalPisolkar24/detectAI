package handlers

import (
	"errors"
	"net/http"

	"connectrpc.com/connect"
	"github.com/google/uuid"
)

const sessionIDHeader = "X-Session-Id"

func sessionID(header http.Header) (uuid.UUID, error) {
	raw := header.Get(sessionIDHeader)
	if raw == "" {
		return uuid.Nil, connect.NewError(connect.CodeUnauthenticated, errors.New("session id required"))
	}
	id, err := uuid.Parse(raw)
	if err != nil {
		return uuid.Nil, connect.NewError(connect.CodeUnauthenticated, errors.New("invalid session id"))
	}
	return id, nil
}
