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
			{"guid":"g1","name":"detectai-web (prod)","account":{"id":123456}},
			{"guid":"g2","name":"detectai-chats (prod)","account":{"id":123456}},
			{"guid":"g3","name":"detectai-web (prod) / incidents","account":{"id":123456}},
			{"guid":"g4","name":"Foreign","account":{"id":999999}}
		`, 4),
	}
	client := &newrelic.Client{HTTP: doer, Endpoint: newrelic.DefaultEndpoint}
	names, err := client.LiveBoardNames(context.Background(), "NRAK-key", "", "123456")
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
		{"truncated", boardResponse(`{"guid":"g1","name":"A","account":{"id":123456}}`, 2), "truncated"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			client := &newrelic.Client{
				HTTP:     &fakeDoer{status: http.StatusOK, body: tc.body},
				Endpoint: newrelic.DefaultEndpoint,
			}
			_, err := client.LiveBoardNames(context.Background(), "NRAK-key", "", "123456")
			if err == nil || !strings.Contains(err.Error(), tc.want) {
				t.Fatalf("err = %v, want %q", err, tc.want)
			}
		})
	}
}

func TestResolveAccount(t *testing.T) {
	doer := &fakeDoer{status: http.StatusOK, body: `{"data":{"actor":{"account":{"id":123456,"name":"detectai-eu"}}}}`}
	client := &newrelic.Client{HTTP: doer}
	id, name, err := client.ResolveAccount(context.Background(), "NRAK-key", "EU", "123456")
	if err != nil {
		t.Fatal(err)
	}
	if id != "123456" || name != "detectai-eu" {
		t.Fatalf("account = %q / %q", id, name)
	}
	if doer.req.Header.Get("API-Key") != "NRAK-key" {
		t.Errorf("API-Key = %q", doer.req.Header.Get("API-Key"))
	}
	if doer.req.URL.String() != newrelic.DefaultEndpoint {
		t.Errorf("url = %s, want EU endpoint", doer.req.URL)
	}
	if !strings.Contains(doer.sent, "account(id: $id)") || !strings.Contains(doer.sent, `"id":123456`) {
		t.Errorf("query = %s, want the account id passed as a variable", doer.sent)
	}
}

func TestResolveAccountRegionEndpoint(t *testing.T) {
	doer := &fakeDoer{status: http.StatusOK, body: `{"data":{"actor":{"account":{"id":123456,"name":"us-acct"}}}}`}
	client := &newrelic.Client{HTTP: doer}
	if _, _, err := client.ResolveAccount(context.Background(), "NRAK-key", "US", "123456"); err != nil {
		t.Fatal(err)
	}
	if doer.req.URL.String() != "https://api.newrelic.com/graphql" {
		t.Errorf("url = %s, want US endpoint", doer.req.URL)
	}
}

func TestResolveAccountFailures(t *testing.T) {
	for _, tc := range []struct {
		name      string
		body      string
		accountID string
		want      string
	}{
		{"graphql error", `{"errors":[{"message":"bad key"}],"data":{}}`, "123456", "bad key"},
		{"account not visible", `{"data":{"actor":{"account":null}}}`, "123456", "not visible"},
		{"missing name", `{"data":{"actor":{"account":{"id":123456}}}}`, "123456", "no account name"},
		{"missing id", `{"data":{"actor":{"account":{"name":"detectai-eu"}}}}`, "123456", "no account id"},
		{"non-numeric id", ``, "abc", "must be numeric"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			doer := &fakeDoer{status: http.StatusOK, body: tc.body}
			client := &newrelic.Client{HTTP: doer}
			_, _, err := client.ResolveAccount(context.Background(), "NRAK-key", "EU", tc.accountID)
			if err == nil || !strings.Contains(err.Error(), tc.want) {
				t.Fatalf("err = %v, want %q", err, tc.want)
			}
			if tc.name == "non-numeric id" && doer.sent != "" {
				t.Errorf("no request should be sent for a non-numeric id: %s", doer.sent)
			}
		})
	}
}

func TestLiveBoardsReturnsGUIDs(t *testing.T) {
	doer := &fakeDoer{
		status: http.StatusOK,
		body: `{"data":{"actor":{"entitySearch":{"count":3,"results":{"entities":[
			{"guid":"g1","name":"detectai-web (prod)","account":{"id":123456},"tags":[{"key":"managed-by","values":["terraform"]}]},
			{"guid":"g2","name":"detectai-web (prod) / incidents","account":{"id":123456},"tags":[{"key":"managed-by","values":["terraform"]}]},
			{"guid":"g3","name":"Foreign","account":{"id":999999},"tags":[]}
		]}}}}}`,
	}
	client := &newrelic.Client{HTTP: doer, Endpoint: newrelic.DefaultEndpoint}
	boards, err := client.LiveBoards(context.Background(), "NRAK-key", "", "123456")
	if err != nil {
		t.Fatal(err)
	}
	if len(boards) != 1 || boards[0].ID != "g1" || boards[0].Name != "detectai-web (prod)" || !boards[0].TerraformManaged {
		t.Fatalf("boards = %+v", boards)
	}
}

func TestAccountAlertsParsesAllFamilies(t *testing.T) {
	doer := &fakeDoer{
		status: http.StatusOK,
		body: `{"data":{"actor":{"account":{
			"alerts":{
				"policiesSearch":{"policies":[{"id":"111","name":"detectai-web-prod"}]},
				"nrqlConditionsSearch":{"nrqlConditions":[{"id":"222","name":"Web 5xx share high","policyId":"111"}]}
			},
			"aiNotifications":{
				"destinations":{"entities":[{"id":"d1","name":"detectai-email-prod"}]},
				"channels":{"entities":[{"id":"c1","name":"detectai-email-prod"}]}
			},
			"aiWorkflows":{"workflows":{"entities":[{"id":"w1","name":"detectai-email-all-prod"}]}}
		}}}}`,
	}
	client := &newrelic.Client{HTTP: doer}
	alerts, err := client.AccountAlerts(context.Background(), "NRAK-key", "EU", "123456")
	if err != nil {
		t.Fatal(err)
	}
	if len(alerts.Policies) != 1 || alerts.Policies[0].ID != "111" || alerts.Policies[0].Name != "detectai-web-prod" {
		t.Fatalf("policies = %+v", alerts.Policies)
	}
	if len(alerts.Conditions) != 1 || alerts.Conditions[0].ID != "222" || alerts.Conditions[0].PolicyID != "111" {
		t.Fatalf("conditions = %+v", alerts.Conditions)
	}
	if len(alerts.Destinations) != 1 || alerts.Destinations[0].ID != "d1" {
		t.Fatalf("destinations = %+v", alerts.Destinations)
	}
	if len(alerts.Channels) != 1 || alerts.Channels[0].ID != "c1" {
		t.Fatalf("channels = %+v", alerts.Channels)
	}
	if len(alerts.Workflows) != 1 || alerts.Workflows[0].ID != "w1" {
		t.Fatalf("workflows = %+v", alerts.Workflows)
	}
	if !strings.Contains(doer.sent, `"id":123456`) {
		t.Errorf("query variables = %s, want the account id", doer.sent)
	}
}

func TestBadStatusFails(t *testing.T) {
	client := &newrelic.Client{
		HTTP:     &fakeDoer{status: http.StatusUnauthorized, body: "denied"},
		Endpoint: newrelic.DefaultEndpoint,
	}
	_, err := client.LiveBoardNames(context.Background(), "NRAK-key", "", "123456")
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
		fmt.Fprint(w, boardResponse(`{"guid":"g1","name":"A","account":{"id":123456}}`, 1))
	}))
	defer server.Close()

	client := newrelic.New()
	client.Endpoint = server.URL
	client.HTTP = server.Client()
	names, err := client.LiveBoardNames(context.Background(), "NRAK-key", "", "123456")
	if err != nil {
		t.Fatal(err)
	}
	if calls != 1 || len(names) != 1 || names[0] != "A" {
		t.Fatalf("calls = %d, names = %v", calls, names)
	}
}
