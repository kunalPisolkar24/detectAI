package newrelic_test

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/kunalPisolkar24/detectAI/tools/orbit/internal/newrelic"
)

type fakeDoer struct {
	status int
	body   string
	err    error
	req    *http.Request
	sent   string
}

func (f *fakeDoer) Do(req *http.Request) (*http.Response, error) {
	f.req = req
	data, _ := io.ReadAll(req.Body)
	f.sent = string(data)
	if f.err != nil {
		return nil, f.err
	}
	return &http.Response{
		StatusCode: f.status,
		Status:     fmt.Sprintf("%d test", f.status),
		Body:       io.NopCloser(strings.NewReader(f.body)),
	}, nil
}

func boardResponse(entities string, count int) string {
	return fmt.Sprintf(`{"data":{"actor":{"entitySearch":{"count":%d,"results":{"entities":[%s]}}}}}`, count, entities)
}

func TestLiveBoardNamesFiltersAccountAndPageEntities(t *testing.T) {
	doer := &fakeDoer{
		status: http.StatusOK,
		body: boardResponse(`
			{"name":"detectai-web (prod)","account":{"id":123456}},
			{"name":"detectai-chats (prod)","account":{"id":123456}},
			{"name":"detectai-web (prod) / incidents","account":{"id":123456}},
			{"name":"Foreign","account":{"id":999999}}
		`, 4),
	}
	client := &newrelic.Client{HTTP: doer, Endpoint: newrelic.DefaultEndpoint}
	names, err := client.LiveBoardNames(context.Background(), "NRAK-key", "123456")
	if err != nil {
		t.Fatal(err)
	}
	if len(names) != 2 || names[0] != "detectai-web (prod)" || names[1] != "detectai-chats (prod)" {
		t.Fatalf("names = %v", names)
	}
	if doer.req.Method != http.MethodPost || doer.req.URL.String() != newrelic.DefaultEndpoint {
		t.Errorf("request = %s %s", doer.req.Method, doer.req.URL)
	}
	if doer.req.Header.Get("API-Key") != "NRAK-key" || doer.req.Header.Get("Content-Type") != "application/json" {
		t.Errorf("headers = %v", doer.req.Header)
	}
	if !strings.Contains(doer.sent, "domain = 'VIZ'") || !strings.Contains(doer.sent, "type = 'DASHBOARD'") {
		t.Errorf("query = %s", doer.sent)
	}
}

func TestGraphqlErrorsAndTruncationFail(t *testing.T) {
	for _, tc := range []struct {
		name string
		body string
		want string
	}{
		{"errors", `{"errors":[{"message":"bad key"}],"data":{}}`, "bad key"},
		{"truncated", boardResponse(`{"name":"A","account":{"id":123456}}`, 2), "truncated"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			client := &newrelic.Client{
				HTTP:     &fakeDoer{status: http.StatusOK, body: tc.body},
				Endpoint: newrelic.DefaultEndpoint,
			}
			_, err := client.LiveBoardNames(context.Background(), "NRAK-key", "123456")
			if err == nil || !strings.Contains(err.Error(), tc.want) {
				t.Fatalf("err = %v, want %q", err, tc.want)
			}
		})
	}
}

func TestBadStatusFails(t *testing.T) {
	client := &newrelic.Client{
		HTTP:     &fakeDoer{status: http.StatusUnauthorized, body: "denied"},
		Endpoint: newrelic.DefaultEndpoint,
	}
	_, err := client.LiveBoardNames(context.Background(), "NRAK-key", "123456")
	if err == nil || !strings.Contains(err.Error(), "401") {
		t.Fatalf("err = %v", err)
	}
}

func TestClientUsesConfiguredEndpoint(t *testing.T) {
	var calls int
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls++
		if r.Header.Get("API-Key") != "NRAK-key" {
			t.Errorf("API-Key = %q", r.Header.Get("API-Key"))
		}
		fmt.Fprint(w, boardResponse(`{"name":"A","account":{"id":123456}}`, 1))
	}))
	defer server.Close()

	client := newrelic.New()
	client.Endpoint = server.URL
	client.HTTP = server.Client()
	names, err := client.LiveBoardNames(context.Background(), "NRAK-key", "123456")
	if err != nil {
		t.Fatal(err)
	}
	if calls != 1 || len(names) != 1 || names[0] != "A" {
		t.Fatalf("calls = %d, names = %v", calls, names)
	}
}
