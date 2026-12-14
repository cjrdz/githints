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

// Refresh fetches a new token, retrying transient errors; the lock is held
// only to store the result, so requests never wait on the endpoint.
func (c *Client) Refresh() error {
	var err error
	for i := 0; i < 4; i++ {
		var t string
		if t, err = c.fetch(); err == nil {
			c.mu.Lock()
			c.token = t
			c.mu.Unlock()
			return nil
		}
		time.Sleep(time.Duration(i+1) * 20 * time.Millisecond)
	}
	return err
}
GO
