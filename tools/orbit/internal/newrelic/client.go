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

const boardQuery = `query {
  actor { entitySearch(query: "domain = 'VIZ' AND type = 'DASHBOARD'") {
    count
    results { entities { guid name account { id } tags { key values } } }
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
	return &Client{HTTP: &http.Client{Timeout: 30 * time.Second}}
}

func (c *Client) endpoint(region string) (string, error) {
	if c.Endpoint != "" {
		return c.Endpoint, nil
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
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoint, bytes.NewReader(payload))
	if err != nil {
		return nil, fmt.Errorf("build New Relic request: %w", err)
	}
	req.Header.Set("API-Key", apiKey)
	req.Header.Set("Content-Type", "application/json")

	httpClient := c.HTTP
	if httpClient == nil {
		httpClient = http.DefaultClient
	}
	resp, err := httpClient.Do(req)
	if err != nil {
		return nil, fmt.Errorf("query New Relic: %w", err)
	}
	defer resp.Body.Close()
	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, fmt.Errorf("read New Relic response: %w", err)
	}
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("New Relic returned %s: %s", resp.Status, strings.TrimSpace(string(body)))
	}
	var probe struct {
		Errors []struct {
			Message string `json:"message"`
		} `json:"errors"`
	}
	if err := json.Unmarshal(body, &probe); err == nil && len(probe.Errors) > 0 {
		return nil, fmt.Errorf("New Relic query: %s", probe.Errors[0].Message)
	}
	return body, nil
}

func (c *Client) ResolveAccount(ctx context.Context, apiKey, region, accountID string) (string, string, error) {
	if accountID == "" {
		accountID = "123456"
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
	return account.ID.String(), account.Name, nil
}

func (c *Client) LiveBoardNames(ctx context.Context, apiKey, accountID string) ([]string, error) {
	boards, err := c.LiveBoards(ctx, apiKey, accountID)
	if err != nil {
		return nil, err
	}
	names := make([]string, 0, len(boards))
	for _, board := range boards {
		names = append(names, board.Name)
	}
	return names, nil
}

func (c *Client) LiveBoards(ctx context.Context, apiKey, accountID string) ([]Board, error) {
	body, err := c.do(ctx, apiKey, "", boardQuery, nil)
	if err != nil {
		return nil, err
	}

	var result struct {
		Data struct {
			Actor struct {
				EntitySearch struct {
					Count   int `json:"count"`
					Results struct {
						Entities []boardEntity `json:"entities"`
					} `json:"results"`
				} `json:"entitySearch"`
			} `json:"actor"`
		} `json:"data"`
	}
	if err := json.Unmarshal(body, &result); err != nil {
		return nil, fmt.Errorf("decode New Relic response: %w", err)
	}
	search := result.Data.Actor.EntitySearch
	if len(search.Results.Entities) != search.Count {
		return nil, fmt.Errorf("New Relic entity search truncated: %d of %d", len(search.Results.Entities), search.Count)
	}

	boards := make([]Board, 0, len(search.Results.Entities))
	for _, entity := range search.Results.Entities {
		if accountID != "" && string(entity.Account.ID) != accountID {
			continue
		}
		if strings.Contains(entity.Name, " / ") {
			continue
		}
		boards = append(boards, Board{ID: entity.GUID, Name: entity.Name, TerraformManaged: entity.terraformManaged()})
	}
	return boards, nil
}

const alertsQuery = `query($id: Int!) { actor { account(id: $id) {
  alerts {
    policiesSearch { policies { id name } }
    nrqlConditionsSearch { nrqlConditions { id name policyId } }
  }
  aiNotifications {
    destinations { entities { id name } }
    channels { entities { id name } }
  }
  aiWorkflows { workflows { entities { id name } } }
} } }`

func (c *Client) AccountAlerts(ctx context.Context, apiKey, region, accountID string) (Alerts, error) {
	var alerts Alerts
	if accountID == "" {
		accountID = "123456"
	}
	id, err := strconv.Atoi(accountID)
	if err != nil {
		return alerts, fmt.Errorf("NEW_RELIC_ACCOUNT_ID %q must be numeric", accountID)
	}
	body, err := c.do(ctx, apiKey, region, alertsQuery, map[string]any{"id": id})
	if err != nil {
		return alerts, err
	}
	var result struct {
		Data struct {
			Actor struct {
				Account *struct {
					Alerts struct {
						PoliciesSearch struct {
							Policies []struct {
								ID   string `json:"id"`
								Name string `json:"name"`
							} `json:"policies"`
						} `json:"policiesSearch"`
						ConditionsSearch struct {
							Conditions []struct {
								ID       string `json:"id"`
								Name     string `json:"name"`
								PolicyID string `json:"policyId"`
							} `json:"nrqlConditions"`
						} `json:"nrqlConditionsSearch"`
					} `json:"alerts"`
					Notifications struct {
						Destinations struct {
							Entities []struct {
								ID   string `json:"id"`
								Name string `json:"name"`
							} `json:"entities"`
						} `json:"destinations"`
						Channels struct {
							Entities []struct {
								ID   string `json:"id"`
								Name string `json:"name"`
							} `json:"entities"`
						} `json:"channels"`
					} `json:"aiNotifications"`
					Workflows struct {
						Workflows struct {
							Entities []struct {
								ID   string `json:"id"`
								Name string `json:"name"`
							} `json:"entities"`
						} `json:"workflows"`
					} `json:"aiWorkflows"`
				} `json:"account"`
			} `json:"actor"`
		} `json:"data"`
	}
	if err := json.Unmarshal(body, &result); err != nil {
		return alerts, fmt.Errorf("decode New Relic response: %w", err)
	}
	account := result.Data.Actor.Account
	if account == nil {
		return alerts, fmt.Errorf("account %s is not visible to this API key; check NEW_RELIC_ACCOUNT_ID", accountID)
	}
	for _, policy := range account.Alerts.PoliciesSearch.Policies {
		alerts.Policies = append(alerts.Policies, Policy{ID: policy.ID, Name: policy.Name})
	}
	for _, condition := range account.Alerts.ConditionsSearch.Conditions {
		alerts.Conditions = append(alerts.Conditions, Condition{ID: condition.ID, Name: condition.Name, PolicyID: condition.PolicyID})
	}
	for _, entity := range account.Notifications.Destinations.Entities {
		alerts.Destinations = append(alerts.Destinations, Policy{ID: entity.ID, Name: entity.Name})
	}
	for _, entity := range account.Notifications.Channels.Entities {
		alerts.Channels = append(alerts.Channels, Policy{ID: entity.ID, Name: entity.Name})
	}
	for _, entity := range account.Workflows.Workflows.Entities {
		alerts.Workflows = append(alerts.Workflows, Policy{ID: entity.ID, Name: entity.Name})
	}
	return alerts, nil
}
