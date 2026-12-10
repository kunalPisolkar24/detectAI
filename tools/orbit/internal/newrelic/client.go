package newrelic

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strconv"
	"strings"
	"time"
)

const DefaultEndpoint = "https://api.eu.newrelic.com/graphql"

const boardQuery = `query($cursor: String) {
  actor { entitySearch(query: "domain = 'VIZ' AND type = 'DASHBOARD'") {
    count
    results(cursor: $cursor) { nextCursor entities { guid name account { id } tags { key values } } }
  } }
}`

const accountQuery = `query($id: Int!) { actor { account(id: $id) { id name } } }`

type Doer interface {
	Do(req *http.Request) (*http.Response, error)
}

type Client struct {
	HTTP     Doer
	Endpoint string
}

func New() *Client {
	return &Client{HTTP: &http.Client{
		Timeout: 30 * time.Second,
		CheckRedirect: func(req *http.Request, via []*http.Request) error {
			if len(via) > 10 {
				return fmt.Errorf("too many redirects")
			}
			if len(via) > 0 && req.URL.Host != via[0].URL.Host {
				return fmt.Errorf("refusing cross-host redirect from %s to %s (would forward the API key)", via[0].URL.Host, req.URL.Host)
			}
			return nil
		},
	}}
}

func (c *Client) endpoint(region string) (string, error) {
	if c.Endpoint != "" {
		if strings.HasPrefix(c.Endpoint, "https://") {
			return c.Endpoint, nil
		}
		if strings.HasPrefix(c.Endpoint, "http://localhost") || strings.HasPrefix(c.Endpoint, "http://127.0.0.1") || strings.HasPrefix(c.Endpoint, "http://[::1]") {
			return c.Endpoint, nil
		}
		return "", fmt.Errorf("New Relic endpoint %q must be HTTPS (plain HTTP is only allowed for loopback test endpoints)", c.Endpoint)
	}
	switch strings.ToUpper(region) {
	case "", "EU":
		return DefaultEndpoint, nil
	case "US":
		return "https://api.newrelic.com/graphql", nil
	case "JP":
		return "https://api.jp.newrelic.com/graphql", nil
	default:
		return "", fmt.Errorf("unsupported New Relic region %q", region)
	}
}

type Board struct {
	ID               string
	Name             string
	TerraformManaged bool
}

type Policy struct {
	ID   string
	Name string
}

type Condition struct {
	ID       string
	Name     string
	PolicyID string
}

type Alerts struct {
	Policies     []Policy
	Conditions   []Condition
	Destinations []Policy
	Channels     []Policy
	Workflows    []Policy
}

type boardEntity struct {
	GUID    string `json:"guid"`
	Name    string `json:"name"`
	Account struct {
		ID json.Number `json:"id"`
	} `json:"account"`
	Tags []struct {
		Key    string   `json:"key"`
		Values []string `json:"values"`
	} `json:"tags"`
}

func (e boardEntity) terraformManaged() bool {
	for _, tag := range e.Tags {
		if tag.Key != "managed-by" {
			continue
		}
		for _, value := range tag.Values {
			if value == "terraform" {
				return true
			}
		}
	}
	return false
}

func (c *Client) do(ctx context.Context, apiKey, region, query string, variables map[string]any) ([]byte, error) {
	if apiKey == "" {
		return nil, fmt.Errorf("New Relic API key is required")
	}
	payload, err := json.Marshal(struct {
		Query     string         `json:"query"`
		Variables map[string]any `json:"variables,omitempty"`
	}{Query: query, Variables: variables})
	if err != nil {
		return nil, fmt.Errorf("encode New Relic query: %w", err)
	}
	endpoint, err := c.endpoint(region)
	if err != nil {
		return nil, err
	}
	httpClient := c.HTTP
	if httpClient == nil {
		httpClient = &http.Client{Timeout: 30 * time.Second}
	}
	var lastErr error
	for attempt := 0; attempt < 3; attempt++ {
		body, retryAfter, err := c.doOnce(ctx, httpClient, endpoint, apiKey, payload)
		if err == nil {
			return body, nil
		}
		lastErr = err
		if retryAfter < 0 || attempt == 2 {
			break
		}
		wait := retryAfter
		if wait == 0 {
			wait = time.Duration(1<<attempt) * 250 * time.Millisecond
		}
		select {
		case <-ctx.Done():
			return nil, ctx.Err()
		case <-time.After(wait):
		}
	}
	return nil, lastErr
}

// doOnce performs one attempt. retryAfter >= 0 means the failure is
// retryable (429/5xx) and how long to wait (0 = caller's default backoff).
func (c *Client) doOnce(ctx context.Context, httpClient Doer, endpoint, apiKey string, payload []byte) ([]byte, time.Duration, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoint, bytes.NewReader(payload))
	if err != nil {
		return nil, -1, fmt.Errorf("build New Relic request: %w", err)
	}
	req.Header.Set("API-Key", apiKey)
	req.Header.Set("Content-Type", "application/json")

	resp, err := httpClient.Do(req)
	if err != nil {
		if ctx.Err() != nil {
			return nil, -1, fmt.Errorf("query New Relic: %w", ctx.Err())
		}
		// Transient transport failures (DNS, resets, timeouts) are retryable.
		return nil, 0, fmt.Errorf("query New Relic: %w", err)
	}
	defer resp.Body.Close()
	body, err := io.ReadAll(io.LimitReader(resp.Body, (4<<20)+1))
	if err != nil {
		return nil, -1, fmt.Errorf("read New Relic response: %w", err)
	}
	if len(body) > 4<<20 {
		return nil, -1, fmt.Errorf("New Relic response exceeds the 4MiB limit")
	}
	if resp.StatusCode != http.StatusOK {
		text := strings.TrimSpace(string(body))
		if runes := []rune(text); len(runes) > 512 {
			text = string(runes[:512])
		}
		retryAfter := time.Duration(-1)
		if resp.StatusCode == http.StatusTooManyRequests || resp.StatusCode >= 500 {
			retryAfter = 0
			if wait, ok := parseRetryAfter(resp.Header.Get("Retry-After")); ok {
				retryAfter = wait
			}
		}
		return nil, retryAfter, fmt.Errorf("New Relic returned %s: %s", resp.Status, text)
	}
	var probe struct {
		Errors []struct {
			Message string `json:"message"`
		} `json:"errors"`
	}
	if err := json.Unmarshal(body, &probe); err == nil && len(probe.Errors) > 0 && probe.Errors[0].Message != "" {
		return nil, -1, fmt.Errorf("New Relic query: %s", probe.Errors[0].Message)
	}
	var raw map[string]json.RawMessage
	if err := json.Unmarshal(body, &raw); err == nil {
		if errorsRaw, present := raw["errors"]; present && string(errorsRaw) != "null" {
			return nil, -1, fmt.Errorf("New Relic query returned errors: %s", strings.TrimSpace(string(body)))
		}
	}
	return body, -1, nil
}

func parseRetryAfter(header string) (time.Duration, bool) {
	if seconds, err := strconv.Atoi(strings.TrimSpace(header)); err == nil && seconds > 0 {
		wait := time.Duration(seconds) * time.Second
		if wait > 30*time.Second {
			wait = 30 * time.Second
		}
		return wait, true
	}
	if when, err := http.ParseTime(header); err == nil {
		wait := time.Until(when)
		if wait <= 0 {
			return 0, true
		}
		if wait > 30*time.Second {
			wait = 30 * time.Second
		}
		return wait, true
	}
	return 0, false
}

func (c *Client) ResolveAccount(ctx context.Context, apiKey, region, accountID string) (string, string, error) {
	if accountID == "" {
		return "", "", fmt.Errorf("NEW_RELIC_ACCOUNT_ID is required")
	}
	id, err := strconv.Atoi(accountID)
	if err != nil {
		return "", "", fmt.Errorf("NEW_RELIC_ACCOUNT_ID %q must be numeric", accountID)
	}
	body, err := c.do(ctx, apiKey, region, accountQuery, map[string]any{"id": id})
	if err != nil {
		return "", "", err
	}
	var result struct {
		Data struct {
			Actor struct {
				Account *struct {
					ID   json.Number `json:"id"`
					Name string      `json:"name"`
				} `json:"account"`
			} `json:"actor"`
		} `json:"data"`
	}
	if err := json.Unmarshal(body, &result); err != nil {
		return "", "", fmt.Errorf("decode New Relic response: %w", err)
	}
	account := result.Data.Actor.Account
	if account == nil {
		return "", "", fmt.Errorf("account %s is not visible to this API key; check NEW_RELIC_ACCOUNT_ID", accountID)
	}
	if account.Name == "" {
		return "", "", fmt.Errorf("New Relic account response has no account name")
	}
	if account.ID.String() == "" {
		return "", "", fmt.Errorf("New Relic account response has no account id")
	}
	returnedID, err := account.ID.Int64()
	if err != nil || returnedID != int64(id) {
		return "", "", fmt.Errorf("New Relic returned account %s, not the requested account %s", account.ID.String(), accountID)
	}
	return account.ID.String(), account.Name, nil
}

func (c *Client) LiveBoardNames(ctx context.Context, apiKey, region, accountID string) ([]string, error) {
	boards, err := c.LiveBoards(ctx, apiKey, region, accountID)
	if err != nil {
		return nil, err
	}
	names := make([]string, 0, len(boards))
	for _, board := range boards {
		names = append(names, board.Name)
	}
	return names, nil
}

func (c *Client) LiveBoards(ctx context.Context, apiKey, region, accountID string) ([]Board, error) {
	if accountID == "" {
		return nil, fmt.Errorf("NEW_RELIC_ACCOUNT_ID is required")
	}
	numericID, err := strconv.Atoi(accountID)
	if err != nil {
		return nil, fmt.Errorf("NEW_RELIC_ACCOUNT_ID %q must be numeric", accountID)
	}
	canonicalAccountID := strconv.Itoa(numericID)
	var boards []Board
	var cursor *string
	count := -1
	totalSeen := 0
	for page := 0; page < 100; page++ {
		body, err := c.do(ctx, apiKey, region, boardQuery, map[string]any{"cursor": cursor})
		if err != nil {
			return nil, err
		}
		var result struct {
			Data struct {
				Actor *struct {
					EntitySearch *struct {
						Count   int `json:"count"`
						Results *struct {
							NextCursor *string       `json:"nextCursor"`
							Entities   []boardEntity `json:"entities"`
						} `json:"results"`
					} `json:"entitySearch"`
				} `json:"actor"`
			} `json:"data"`
		}
		if err := json.Unmarshal(body, &result); err != nil {
			return nil, fmt.Errorf("decode New Relic response: %w", err)
		}
		if result.Data.Actor == nil || result.Data.Actor.EntitySearch == nil || result.Data.Actor.EntitySearch.Results == nil {
			return nil, fmt.Errorf("decode New Relic response: missing entitySearch results")
		}
		search := result.Data.Actor.EntitySearch
		count = search.Count
		totalSeen += len(search.Results.Entities)
		for _, entity := range search.Results.Entities {
			entityAccount := string(entity.Account.ID)
			if n, err := strconv.Atoi(entityAccount); err == nil {
				entityAccount = strconv.Itoa(n)
			}
			if entityAccount != canonicalAccountID {
				continue
			}
			if entity.GUID == "" || entity.Name == "" {
				return nil, fmt.Errorf("decode New Relic response: board entity missing guid or name")
			}
			if strings.Contains(entity.Name, " / ") {
				continue
			}
			boards = append(boards, Board{ID: entity.GUID, Name: entity.Name, TerraformManaged: entity.terraformManaged()})
		}
		cursor = search.Results.NextCursor
		if cursor == nil || *cursor == "" {
			break
		}
		if page == 99 {
			return nil, fmt.Errorf("New Relic entity search pagination did not terminate after 100 pages")
		}
	}
	if count >= 0 && totalSeen != count {
		return nil, fmt.Errorf("New Relic entity search truncated: %d of %d", totalSeen, count)
	}
	return boards, nil
}

const (
	policiesQuery = `query($id: Int!, $cursor: String) { actor { account(id: $id) {
  alerts { policiesSearch(cursor: $cursor) { nextCursor policies { id name } } }
} } }`
	conditionsQuery = `query($id: Int!, $cursor: String) { actor { account(id: $id) {
  alerts { nrqlConditionsSearch(cursor: $cursor) { nextCursor nrqlConditions { id name policyId } } }
} } }`
	destinationsQuery = `query($id: Int!, $cursor: String) { actor { account(id: $id) {
  aiNotifications { destinations(cursor: $cursor) { nextCursor entities { id name } } }
} } }`
	channelsQuery = `query($id: Int!, $cursor: String) { actor { account(id: $id) {
  aiNotifications { channels(cursor: $cursor) { nextCursor entities { id name } } }
} } }`
	workflowsQuery = `query($id: Int!, $cursor: String) { actor { account(id: $id) {
  aiWorkflows { workflows(cursor: $cursor) { nextCursor entities { id name } } }
} } }`
)

func (c *Client) AccountAlerts(ctx context.Context, apiKey, region, accountID string) (Alerts, error) {
	var alerts Alerts
	if accountID == "" {
		return alerts, fmt.Errorf("NEW_RELIC_ACCOUNT_ID is required")
	}
	id, err := strconv.Atoi(accountID)
	if err != nil {
		return alerts, fmt.Errorf("NEW_RELIC_ACCOUNT_ID %q must be numeric", accountID)
	}
	notVisible := func() error {
		return fmt.Errorf("account %s is not visible to this API key; check NEW_RELIC_ACCOUNT_ID", accountID)
	}
	type named struct {
		ID   string `json:"id"`
		Name string `json:"name"`
	}
	fetchPolicies := func(cursor *string) ([]Policy, *string, error) {
		body, err := c.do(ctx, apiKey, region, policiesQuery, map[string]any{"id": id, "cursor": cursor})
		if err != nil {
			return nil, nil, err
		}
		var result struct {
			Data struct {
				Actor struct {
					Account *struct {
						Alerts *struct {
							PoliciesSearch *struct {
								NextCursor *string `json:"nextCursor"`
								Policies   []named `json:"policies"`
							} `json:"policiesSearch"`
						} `json:"alerts"`
					} `json:"account"`
				} `json:"actor"`
			} `json:"data"`
		}
		if err := json.Unmarshal(body, &result); err != nil {
			return nil, nil, fmt.Errorf("decode New Relic response: %w", err)
		}
		if result.Data.Actor.Account == nil {
			return nil, nil, notVisible()
		}
		if result.Data.Actor.Account.Alerts == nil || result.Data.Actor.Account.Alerts.PoliciesSearch == nil {
			return nil, nil, fmt.Errorf("decode New Relic response: missing alerts.policiesSearch")
		}
		search := result.Data.Actor.Account.Alerts.PoliciesSearch
		out := make([]Policy, 0, len(search.Policies))
		for _, p := range search.Policies {
			out = append(out, Policy(p))
		}
		return out, search.NextCursor, nil
	}
	fetchConditions := func(cursor *string) ([]Condition, *string, error) {
		body, err := c.do(ctx, apiKey, region, conditionsQuery, map[string]any{"id": id, "cursor": cursor})
		if err != nil {
			return nil, nil, err
		}
		var result struct {
			Data struct {
				Actor struct {
					Account *struct {
						Alerts *struct {
							ConditionsSearch *struct {
								NextCursor *string `json:"nextCursor"`
								Conditions []struct {
									ID       string `json:"id"`
									Name     string `json:"name"`
									PolicyID string `json:"policyId"`
								} `json:"nrqlConditions"`
							} `json:"nrqlConditionsSearch"`
						} `json:"alerts"`
					} `json:"account"`
				} `json:"actor"`
			} `json:"data"`
		}
		if err := json.Unmarshal(body, &result); err != nil {
			return nil, nil, fmt.Errorf("decode New Relic response: %w", err)
		}
		if result.Data.Actor.Account == nil {
			return nil, nil, notVisible()
		}
		if result.Data.Actor.Account.Alerts == nil || result.Data.Actor.Account.Alerts.ConditionsSearch == nil {
			return nil, nil, fmt.Errorf("decode New Relic response: missing alerts.nrqlConditionsSearch")
		}
		search := result.Data.Actor.Account.Alerts.ConditionsSearch
		out := make([]Condition, 0, len(search.Conditions))
		for _, cond := range search.Conditions {
			out = append(out, Condition{ID: cond.ID, Name: cond.Name, PolicyID: cond.PolicyID})
		}
		return out, search.NextCursor, nil
	}
	fetchEntities := func(query, root string) func(*string) ([]Policy, *string, error) {
		return func(cursor *string) ([]Policy, *string, error) {
			body, err := c.do(ctx, apiKey, region, query, map[string]any{"id": id, "cursor": cursor})
			if err != nil {
				return nil, nil, err
			}
			account, next, err := decodeEntityPage(body, root)
			if err != nil {
				return nil, nil, err
			}
			if account == nil {
				return nil, nil, notVisible()
			}
			out := make([]Policy, 0, len(account))
			for _, e := range account {
				out = append(out, Policy{ID: e.ID, Name: e.Name})
			}
			return out, next, nil
		}
	}

	if alerts.Policies, err = paginate(fetchPolicies); err != nil {
		return alerts, err
	}
	if alerts.Conditions, err = paginate(fetchConditions); err != nil {
		return alerts, err
	}
	if alerts.Destinations, err = paginate(fetchEntities(destinationsQuery, "destinations")); err != nil {
		return alerts, err
	}
	if alerts.Channels, err = paginate(fetchEntities(channelsQuery, "channels")); err != nil {
		return alerts, err
	}
	if alerts.Workflows, err = paginate(fetchEntities(workflowsQuery, "workflows")); err != nil {
		return alerts, err
	}
	return alerts, nil
}

func decodeEntityPage(body []byte, root string) ([]struct {
	ID   string `json:"id"`
	Name string `json:"name"`
}, *string, error) {
	type entity struct {
		ID   string `json:"id"`
		Name string `json:"name"`
	}
	type results struct {
		NextCursor *string  `json:"nextCursor"`
		Entities   []entity `json:"entities"`
	}
	var decoded struct {
		Data struct {
			Actor struct {
				Account *map[string]json.RawMessage `json:"account"`
			} `json:"actor"`
		} `json:"data"`
	}
	if err := json.Unmarshal(body, &decoded); err != nil {
		return nil, nil, fmt.Errorf("decode New Relic response: %w", err)
	}
	if decoded.Data.Actor.Account == nil {
		return nil, nil, nil
	}
	account := *decoded.Data.Actor.Account
	sectionName := root
	if root == "workflows" {
		sectionName = "aiWorkflows"
	} else {
		sectionName = "aiNotifications"
	}
	sectionRaw, ok := account[sectionName]
	if !ok {
		return nil, nil, fmt.Errorf("decode New Relic response: missing %s", sectionName)
	}
	var section map[string]json.RawMessage
	if err := json.Unmarshal(sectionRaw, &section); err != nil {
		return nil, nil, fmt.Errorf("decode New Relic response: %w", err)
	}
	pageRaw, ok := section[root]
	if !ok || string(bytes.TrimSpace(pageRaw)) == "null" {
		return nil, nil, fmt.Errorf("decode New Relic response: missing %s", root)
	}
	var page results
	if err := json.Unmarshal(pageRaw, &page); err != nil {
		return nil, nil, fmt.Errorf("decode New Relic response: %w", err)
	}
	out := make([]struct {
		ID   string `json:"id"`
		Name string `json:"name"`
	}, 0, len(page.Entities))
	for _, e := range page.Entities {
		out = append(out, struct {
			ID   string `json:"id"`
			Name string `json:"name"`
		}{ID: e.ID, Name: e.Name})
	}
	return out, page.NextCursor, nil
}

func paginate[T any](fetch func(cursor *string) ([]T, *string, error)) ([]T, error) {
	var all []T
	var cursor *string
	seen := map[string]bool{}
	for page := 0; page < 100; page++ {
		items, next, err := fetch(cursor)
		if err != nil {
			return nil, err
		}
		all = append(all, items...)
		cursor = next
		if cursor == nil || *cursor == "" {
			return all, nil
		}
		if seen[*cursor] {
			return nil, fmt.Errorf("New Relic pagination repeated cursor %q", *cursor)
		}
		seen[*cursor] = true
	}
	return nil, fmt.Errorf("New Relic pagination did not terminate after 100 pages")
}
