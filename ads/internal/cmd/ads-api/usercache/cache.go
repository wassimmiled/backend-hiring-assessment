// Package usercache caches the answers of the user service: ad reads are heavy and a nickname rarely changes.
package usercache

import (
	"context"
	"sync"
	"time"

	"github.mpi-internal.com/leboncoin/backend-hiring-assessment/common/model"
	usersclient "github.mpi-internal.com/leboncoin/backend-hiring-assessment/users/pkg"
)

// maxEntries bounds the memory used by the cache.
const maxEntries = 10_000

type entry struct {
	user      usersclient.User
	expiresAt time.Time
}

// Client is a UserClient keeping the users returned by GetUserByID in memory for a limited time. Errors are never cached.
type Client struct {
	usersclient.UserClient

	ttl time.Duration
	now func() time.Time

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

// GetUserByID returns the cached user when still fresh, and calls the wrapped client otherwise.
func (c *Client) GetUserByID(ctx context.Context, userID model.UserID) (usersclient.User, error) {
	c.mu.RLock()
	cached, ok := c.entries[userID]
	c.mu.RUnlock()

	if ok && c.now().Before(cached.expiresAt) {
		return cached.user, nil
	}

	user, err := c.UserClient.GetUserByID(ctx, userID)
	if err != nil {
		return usersclient.User{}, err
	}

	c.mu.Lock()
	if len(c.entries) >= maxEntries {
		clear(c.entries)
	}
	c.entries[userID] = entry{user: user, expiresAt: c.now().Add(c.ttl)}
	c.mu.Unlock()

	return user, nil
}
