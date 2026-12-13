package client

import (
	"context"
	"fmt"
	"time"

	driver "github.com/redis/go-redis/v9"
)

const dialTimeout = 5 * time.Second

type Client struct {
	client driver.UniversalClient
}

// New parses the endpoint and constructs the client without dialing.
// Connectivity is established lazily by go-redis on first use and
// re-established per operation, so a constructed client recovers on its
// own when Redis returns.
//
// The scheme selects the protocol: rediss:// endpoints are ElastiCache
// Serverless, which is cluster-mode behind a single endpoint and rejects
// standalone clients with MOVED, so they get a cluster client seeded with
// that endpoint; redis:// endpoints are standalone servers (Docker) and
// keep the single-node client.
func New(endpoint string) (*Client, error) {
	opts, err := clientOptions(endpoint)
	if err != nil {
		return nil, err
	}
	if opts.TLSConfig != nil {
		return &Client{client: driver.NewClusterClient(&driver.ClusterOptions{
			Addrs:                 []string{opts.Addr},
			Username:              opts.Username,
			Password:              opts.Password,
			TLSConfig:             opts.TLSConfig,
			DialTimeout:           opts.DialTimeout,
			ContextTimeoutEnabled: opts.ContextTimeoutEnabled,
		})}, nil
	}
	return &Client{client: driver.NewClient(opts)}, nil
}

func Connect(ctx context.Context, endpoint string) (*Client, error) {
	client, err := New(endpoint)
	if err != nil {
		return nil, err
	}
	if err := client.Ping(ctx); err != nil {
		_ = client.Disconnect(ctx)
		return nil, fmt.Errorf("redis: ping: %w", err)
	}
	return client, nil
}

// clientOptions builds the driver's options for an endpoint. The context
// timeout is enabled because the driver otherwise ignores the caller's
// deadline and waits out the socket timeout, holding a caller for seconds
// while the server stalls.
func clientOptions(endpoint string) (*driver.Options, error) {
	opts, err := driver.ParseURL(endpoint)
	if err != nil {
		return nil, fmt.Errorf("redis: parse endpoint: %w", err)
	}
	opts.DialTimeout = dialTimeout
	opts.ContextTimeoutEnabled = true
	return opts, nil
}

func (c *Client) Raw() driver.UniversalClient {
	return c.client
}

func (c *Client) Ping(ctx context.Context) error {
	return c.client.Ping(ctx).Err()
}

func (c *Client) Disconnect(context.Context) error {
	return c.client.Close()
}
