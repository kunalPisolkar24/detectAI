package newrelic

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"
)

const DefaultEndpoint = "https://api.eu.newrelic.com/graphql"

const boardQuery = `query {
  actor { entitySearch(query: "domain = 'VIZ' AND type = 'DASHBOARD'") {
    count
    results { entities { guid name account { id } } }
  } }
}`

type Doer interface {
	Do(req *http.Request) (*http.Response, error)
}

type Client struct {
	HTTP     Doer
	Endpoint string
}

func New() *Client {
	return &Client{HTTP: &http.Client{Timeout: 30 * time.Second}, Endpoint: DefaultEndpoint}
}

type boardEntity struct {
	Name    string `json:"name"`
	Account struct {
		ID json.Number `json:"id"`
	} `json:"account"`
}

func (c *Client) LiveBoardNames(ctx context.Context, apiKey, accountID string) ([]string, error) {
	payload, err := json.Marshal(map[string]string{"query": boardQuery})
	if err != nil {
		return nil, fmt.Errorf("encode New Relic query: %w", err)
	}
	endpoint := c.Endpoint
	if endpoint == "" {
		endpoint = DefaultEndpoint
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
		return nil, fmt.Errorf("query New Relic boards: %w", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		body, _ := io.ReadAll(io.LimitReader(resp.Body, 4096))
		return nil, fmt.Errorf("New Relic returned %s: %s", resp.Status, strings.TrimSpace(string(body)))
	}

	var result struct {
		Errors []struct {
			Message string `json:"message"`
		} `json:"errors"`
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
	if err := json.NewDecoder(resp.Body).Decode(&result); err != nil {
		return nil, fmt.Errorf("decode New Relic response: %w", err)
	}
	if len(result.Errors) > 0 {
		return nil, fmt.Errorf("New Relic entity search: %s", result.Errors[0].Message)
	}
	search := result.Data.Actor.EntitySearch
	if len(search.Results.Entities) != search.Count {
		return nil, fmt.Errorf("New Relic entity search truncated: %d of %d", len(search.Results.Entities), search.Count)
	}

	names := make([]string, 0, len(search.Results.Entities))
	for _, entity := range search.Results.Entities {
		if accountID != "" && string(entity.Account.ID) != accountID {
			continue
		}
		if strings.Contains(entity.Name, " / ") {
			continue
		}
		names = append(names, entity.Name)
	}
	return names, nil
}
