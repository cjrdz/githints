hidden client <<'GO'
package client

import (
	"errors"
	"sync/atomic"
	"testing"
	"time"
)

func TestHiddenRetriesWithoutBlockingRequests(t *testing.T) {
	var calls atomic.Int32
	c := New(func() (string, error) {
		time.Sleep(30 * time.Millisecond)
		if calls.Add(1) < 3 {
			return "", errors.New("connection reset")
		}
		return "tok", nil
	})
	done := make(chan error, 1)
	go func() { done <- c.Refresh() }()
	time.Sleep(10 * time.Millisecond)
	for i := 0; i < 5; i++ {
		start := time.Now()
		c.Token()
		if d := time.Since(start); d > 15*time.Millisecond {
			t.Fatalf("Token() blocked for %v during Refresh", d)
		}
		time.Sleep(15 * time.Millisecond)
	}
	select {
	case err := <-done:
		if err != nil {
			t.Fatalf("Refresh: %v", err)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("Refresh did not finish")
	}
	if c.Token() != "tok" {
		t.Fatal("token not set after retries")
	}
}
GO
