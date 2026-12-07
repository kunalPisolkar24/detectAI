package chats_test

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"connectrpc.com/connect"
	"golang.org/x/net/http2"
	"golang.org/x/net/http2/h2c"
	"google.golang.org/protobuf/types/known/emptypb"

	chatsclient "github.com/kunalPisolkar24/detectAI/services/users/internal/platform/client/chats"
	"github.com/kunalPisolkar24/detectAI/services/users/internal/platform/observability"
	chatv1 "github.com/kunalPisolkar24/detectAI/services/users/proto/chats"
	"github.com/kunalPisolkar24/detectAI/services/users/proto/chats/chatv1connect"
)

type fakeChats struct {
	apiKey string
	userID string
}

var _ chatv1connect.ChatServiceHandler = (*fakeChats)(nil)

func (f *fakeChats) capture(req interface{ Header() http.Header }) {
	f.apiKey = req.Header().Get("x-api-key")
	f.userID = req.Header().Get("x-user-id")
}

func (f *fakeChats) CreateChat(_ context.Context, req *connect.Request[chatv1.CreateChatRequest]) (*connect.Response[chatv1.Chat], error) {
	f.capture(req)
	return connect.NewResponse(&chatv1.Chat{Id: "chat-1", Title: req.Msg.GetInitialMessage()}), nil
}

func (f *fakeChats) GetChat(_ context.Context, req *connect.Request[chatv1.GetChatRequest]) (*connect.Response[chatv1.Chat], error) {
	f.capture(req)
	return nil, connect.NewError(connect.CodeNotFound, errors.New("chat not found"))
}

func (f *fakeChats) ListChats(context.Context, *connect.Request[chatv1.ListChatsRequest]) (*connect.Response[chatv1.ListChatsResponse], error) {
	return nil, connect.NewError(connect.CodeUnimplemented, errors.New("unused"))
}

func (f *fakeChats) RenameChat(context.Context, *connect.Request[chatv1.RenameChatRequest]) (*connect.Response[chatv1.ChatSummary], error) {
	return nil, connect.NewError(connect.CodeUnimplemented, errors.New("unused"))
}

func (f *fakeChats) DeleteChat(context.Context, *connect.Request[chatv1.DeleteChatRequest]) (*connect.Response[emptypb.Empty], error) {
	return nil, connect.NewError(connect.CodeUnimplemented, errors.New("unused"))
}

func (f *fakeChats) SaveUserMessage(context.Context, *connect.Request[chatv1.SaveUserMessageRequest]) (*connect.Response[chatv1.Message], error) {
	return nil, connect.NewError(connect.CodeUnimplemented, errors.New("unused"))
}

func (f *fakeChats) SaveAnalysisMessage(context.Context, *connect.Request[chatv1.SaveAnalysisMessageRequest]) (*connect.Response[chatv1.Message], error) {
	return nil, connect.NewError(connect.CodeUnimplemented, errors.New("unused"))
}

func (f *fakeChats) GetChatHistory(context.Context, *connect.Request[chatv1.GetChatHistoryRequest]) (*connect.Response[chatv1.GetChatHistoryResponse], error) {
	return nil, connect.NewError(connect.CodeUnimplemented, errors.New("unused"))
}

func newFakeServer(t *testing.T, fake *fakeChats) *httptest.Server {
	t.Helper()
	mux := http.NewServeMux()
	path, handler := chatv1connect.NewChatServiceHandler(fake)
	mux.Handle(path, handler)
	srv := httptest.NewUnstartedServer(h2c.NewHandler(mux, &http2.Server{}))
	srv.Start()
	t.Cleanup(srv.Close)
	return srv
}

type downstreamCall struct {
	service, procedure, code string
}

type recordingTelemetry struct {
	observability.NullTelemetry
	downstream []downstreamCall
}

func (r *recordingTelemetry) RecordDownstream(service, procedure, code string, _ time.Duration) {
	r.downstream = append(r.downstream, downstreamCall{service: service, procedure: procedure, code: code})
}

func TestClientSendsCredentialsAndPreservesCodes(t *testing.T) {
	fake := &fakeChats{}
	srv := newFakeServer(t, fake)
	recorder := &recordingTelemetry{}

	client, err := chatsclient.New(srv.URL, "chats-secret-key-16", 5*time.Second, recorder)
	if err != nil {
		t.Fatalf("New: %v", err)
	}
	ctx := context.Background()

	chat, err := client.CreateChat(ctx, "user-42", &chatv1.CreateChatRequest{InitialMessage: "hi"})
	if err != nil {
		t.Fatalf("CreateChat: %v", err)
	}
	if chat.GetId() != "chat-1" || chat.GetTitle() != "hi" {
		t.Fatalf("unexpected chat: %+v", chat)
	}
	if fake.apiKey != "chats-secret-key-16" || fake.userID != "user-42" {
		t.Fatalf("headers apiKey=%q userID=%q", fake.apiKey, fake.userID)
	}

	if _, err := client.GetChat(ctx, "user-42", &chatv1.GetChatRequest{ChatId: "missing"}); connect.CodeOf(err) != connect.CodeNotFound {
		t.Fatalf("GetChat error = %v, want not_found", err)
	}

	wantDownstream := []downstreamCall{
		{service: "chats", procedure: "CreateChat", code: "ok"},
		{service: "chats", procedure: "GetChat", code: "not_found"},
	}
	if len(recorder.downstream) != len(wantDownstream) {
		t.Fatalf("downstream calls = %+v, want %+v", recorder.downstream, wantDownstream)
	}
	for i := range wantDownstream {
		if recorder.downstream[i] != wantDownstream[i] {
			t.Fatalf("downstream[%d] = %+v, want %+v", i, recorder.downstream[i], wantDownstream[i])
		}
	}
}

func TestNullClientUnavailable(t *testing.T) {
	var client chatsclient.Client = chatsclient.Null{}
	if _, err := client.CreateChat(context.Background(), "user-42", &chatv1.CreateChatRequest{}); connect.CodeOf(err) != connect.CodeUnavailable {
		t.Fatalf("Null.CreateChat error = %v, want unavailable", err)
	}
}
