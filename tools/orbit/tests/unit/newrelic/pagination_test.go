package newrelic_test

import (
	"context"
	"io"
	"net/http"
	"strings"
	"testing"

	"github.com/kunalPisolkar24/detectAI/tools/orbit/internal/newrelic"
)

type pagingDoer struct {
	bodies  []string
	cursors []string
}

func (f *pagingDoer) Do(req *http.Request) (*http.Response, error) {
	body, _ := io.ReadAll(req.Body)
	f.cursors = append(f.cursors, string(body))
	page := f.bodies[0]
	f.bodies = f.bodies[1:]
	return &http.Response{
		StatusCode: http.StatusOK,
		Status:     "200 OK",
		Header:     http.Header{},
		Body:       io.NopCloser(strings.NewReader(page)),
	}, nil
}

func TestLiveBoardsPaginates(t *testing.T) {
	doer := &pagingDoer{bodies: []string{
		`{"data":{"actor":{"entitySearch":{"count":2,"results":{"nextCursor":"abc","entities":[{"guid":"g1","name":"b1","account":{"id":123456},"tags":[]}]}}}}}`,
		`{"data":{"actor":{"entitySearch":{"count":2,"results":{"nextCursor":null,"entities":[{"guid":"g2","name":"b2","account":{"id":123456},"tags":[]}]}}}}}`,
	}}
	client := &newrelic.Client{HTTP: doer}
	boards, err := client.LiveBoards(context.Background(), "NRAK-key", "EU", "123456")
	if err != nil {
		t.Fatal(err)
	}
	if len(boards) != 2 || boards[0].ID != "g1" || boards[1].ID != "g2" {
		t.Fatalf("boards = %+v, want both pages", boards)
	}
	if len(doer.cursors) != 2 || !strings.Contains(doer.cursors[1], "abc") {
		t.Errorf("second request should carry cursor abc: %v", doer.cursors)
	}
}

type flakyDoer struct{ attempts int }

func (f *flakyDoer) Do(_ *http.Request) (*http.Response, error) {
	f.attempts++
	if f.attempts < 3 {
		return &http.Response{
			StatusCode: http.StatusBadGateway,
			Status:     "502 Bad Gateway",
			Header:     http.Header{},
			Body:       io.NopCloser(strings.NewReader("bad gateway")),
		}, nil
	}
	return &http.Response{
		StatusCode: http.StatusOK,
		Status:     "200 OK",
		Header:     http.Header{},
		Body:       io.NopCloser(strings.NewReader(`{"data":{"actor":{"account":{"id":123456,"name":"acct"}}}}`)),
	}, nil
}

func TestDoRetriesTransientFailures(t *testing.T) {
	doer := &flakyDoer{}
	client := &newrelic.Client{HTTP: doer}
	id, _, err := client.ResolveAccount(context.Background(), "NRAK-key", "EU", "123456")
	if err != nil {
		t.Fatal(err)
	}
	if id != "123456" {
		t.Errorf("id = %q", id)
	}
	if doer.attempts != 3 {
		t.Errorf("attempts = %d, want 3 (2 retries)", doer.attempts)
	}
}
