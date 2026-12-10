package newrelic_test

import (
	"context"
	"net/http"
	"strings"
	"testing"

	"github.com/kunalPisolkar24/detectAI/tools/orbit/internal/newrelic"
)

func TestEmptyAccountIDIsAnErrorNotMockFallback(t *testing.T) {
	doer := &fakeDoer{status: http.StatusOK, body: `{"data":{"actor":{"account":{"id":123456,"name":"x"}}}}`}
	client := &newrelic.Client{HTTP: doer}
	if _, _, err := client.ResolveAccount(context.Background(), "NRAK-key", "EU", ""); err == nil || !strings.Contains(err.Error(), "NEW_RELIC_ACCOUNT_ID is required") {
		t.Fatalf("ResolveAccount err = %v, want required error", err)
	}
	if _, err := client.LiveBoards(context.Background(), "NRAK-key", "EU", ""); err == nil || !strings.Contains(err.Error(), "NEW_RELIC_ACCOUNT_ID is required") {
		t.Fatalf("LiveBoards err = %v, want required error", err)
	}
	if _, err := client.AccountAlerts(context.Background(), "NRAK-key", "EU", ""); err == nil || !strings.Contains(err.Error(), "NEW_RELIC_ACCOUNT_ID is required") {
		t.Fatalf("AccountAlerts err = %v, want required error", err)
	}
	if doer.sent != "" {
		t.Errorf("no request should be sent without an account id, sent %q", doer.sent)
	}
}
