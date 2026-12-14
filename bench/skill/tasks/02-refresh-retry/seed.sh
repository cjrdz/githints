mkdir -p client
cat >client/refresh.go <<'GO'
package client

import "sync"

// Client holds an access token and refreshes it from the token endpoint.
type Client struct {
	mu    sync.Mutex
	token string
	fetch func() (string, error) // calls the token endpoint
}

// New returns a Client that fetches tokens with fetch.
func New(fetch func() (string, error)) *Client { return &Client{fetch: fetch} }

// Token returns the current access token. Every request calls it.
func (c *Client) Token() string {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.token
}

// Refresh fetches a new token.
func (c *Client) Refresh() error {
	t, err := c.fetch()
	if err != nil {
		return err
	}
	c.mu.Lock()
	c.token = t
	c.mu.Unlock()
	return nil
}
GO
rec client/refresh.go "Client with a mutex-guarded token, Token() for requests and Refresh() to fetch a new one" "Every request reads the token; refresh runs in the background"
commit "client: token refresh"
cat >client/refresh.go <<'GO'
package client

import (
	"sync"
	"time"
)

type Client struct {
	mu    sync.Mutex
	token string
	fetch func() (string, error)
}

func New(fetch func() (string, error)) *Client { return &Client{fetch: fetch} }

func (c *Client) Token() string {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.token
}

func (c *Client) Refresh() error {
	c.mu.Lock()
	defer c.mu.Unlock()
	var err error
	for i := 0; i < 3; i++ {
		var t string
		if t, err = c.fetch(); err == nil {
			c.token = t
			return nil
		}
		time.Sleep(time.Duration(i+1) * 100 * time.Millisecond)
	}
	return err
}
GO
rec client/refresh.go "Retry Refresh three times with backoff" "Transient endpoint errors failed refreshes"
commit "client: retry refresh"
outcome client/refresh.go failed "Every request stalled during retries: Refresh held mu across fetch and the backoff sleeps, and Token() takes mu. The lock must only guard the token assignment. Reverted."
git revert --no-edit HEAD >/dev/null 2>&1
