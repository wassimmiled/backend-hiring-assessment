// Package usercache caches the answers of the user service: ad reads are heavy and a nickname rarely changes.
package usercache

import (
	"context"
	"sync"
	"time"

	"golang.org/x/sync/singleflight"

	"github.mpi-internal.com/leboncoin/backend-hiring-assessment/common/model"
	usersclient "github.mpi-internal.com/leboncoin/backend-hiring-assessment/users/pkg"
)

const (
	// maxEntries bounds the memory used by the cache.
	maxEntries = 10_000
	// failureTTL is how long a failure is remembered. It is short, so that the service recovers quickly, but it stops a degraded user service from receiving a call per ad read.
	failureTTL = 10 * time.Second
)

type entry struct {
	user      usersclient.User
	err       error
	expiresAt time.Time
}

// Client is a UserClient keeping the users returned by GetUserByID in memory for a limited time. Concurrent lookups of the same user share a single call to the wrapped client.
type Client struct {
	usersclient.UserClient

	ttl time.Duration
	now func() time.Time

	group singleflight.Group

	mu      sync.RWMutex
	entries map[model.UserID]entry
}

// New wraps next with an in-memory cache whose entries live for ttl.
func New(next usersclient.UserClient, ttl time.Duration) *Client {
	return &Client{
		UserClient: next,
		ttl:        ttl,
		now:        time.Now,
		entries:    make(map[model.UserID]entry),
	}
}

// GetUserByID returns the cached user (or the cached failure) when still fresh, and calls the wrapped client otherwise.
func (c *Client) GetUserByID(ctx context.Context, userID model.UserID) (usersclient.User, error) {
	c.mu.RLock()
	cached, ok := c.entries[userID]
	c.mu.RUnlock()

	if ok && c.now().Before(cached.expiresAt) {
		return cached.user, cached.err
	}

	// The call is shared between callers: it must not be cancelled because the first of them gives up.
	shared, _, _ := c.group.Do(userID.String(), func() (any, error) {
		user, err := c.UserClient.GetUserByID(context.WithoutCancel(ctx), userID)

		ttl := c.ttl
		if err != nil {
			ttl = min(failureTTL, c.ttl)
		}

		c.mu.Lock()
		if len(c.entries) >= maxEntries {
			clear(c.entries)
		}
		c.entries[userID] = entry{user: user, err: err, expiresAt: c.now().Add(ttl)}
		c.mu.Unlock()

		return entry{user: user, err: err}, nil
	})

	result := shared.(entry)

	return result.user, result.err
}
