package usercache

import (
	"context"
	"errors"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"
	"github.mpi-internal.com/leboncoin/backend-hiring-assessment/common/model"
	usersclient "github.mpi-internal.com/leboncoin/backend-hiring-assessment/users/pkg"
	mockusers "github.mpi-internal.com/leboncoin/backend-hiring-assessment/users/pkg/mock"
)

func TestGetUserByID(t *testing.T) {
	ctx := context.Background()
	alice := usersclient.User{UserID: "u1", Nickname: "alice"}

	t.Run("serves from cache until the ttl expires", func(t *testing.T) {
		m := mockusers.New(t)
		m.On("GetUserByID", mock.Anything, alice.UserID).Return(alice, nil).Twice()

		now := time.Now()
		c := New(m, time.Minute)
		c.now = func() time.Time { return now }

		for range 3 {
			got, err := c.GetUserByID(ctx, alice.UserID)
			require.NoError(t, err)
			assert.Equal(t, alice, got)
		}

		now = now.Add(2 * time.Minute)

		_, err := c.GetUserByID(ctx, alice.UserID)
		require.NoError(t, err)
	})

	t.Run("remembers a failure briefly, then retries", func(t *testing.T) {
		m := mockusers.New(t)
		boom := errors.New("down")
		m.On("GetUserByID", mock.Anything, alice.UserID).Return(usersclient.User{}, boom).Twice()

		now := time.Now()
		c := New(m, time.Minute)
		c.now = func() time.Time { return now }

		for range 3 {
			_, err := c.GetUserByID(ctx, alice.UserID)
			assert.ErrorIs(t, err, boom)
		}

		now = now.Add(failureTTL + time.Second)

		_, err := c.GetUserByID(ctx, alice.UserID)
		assert.ErrorIs(t, err, boom)
	})

	t.Run("shares one call between concurrent lookups", func(t *testing.T) {
		var calls atomic.Int32
		release := make(chan struct{})
		c := New(slowClient{calls: &calls, release: release, user: alice}, time.Minute)

		var wg sync.WaitGroup
		for range 20 {
			wg.Add(1)

			go func() {
				defer wg.Done()

				got, err := c.GetUserByID(ctx, alice.UserID)
				assert.NoError(t, err)
				assert.Equal(t, alice, got)
			}()
		}

		time.Sleep(50 * time.Millisecond)
		close(release)
		wg.Wait()

		assert.Equal(t, int32(1), calls.Load())
	})
}

type slowClient struct {
	usersclient.UserClient

	calls   *atomic.Int32
	release chan struct{}
	user    usersclient.User
}

func (s slowClient) GetUserByID(context.Context, model.UserID) (usersclient.User, error) {
	s.calls.Add(1)
	<-s.release

	return s.user, nil
}

func TestTheCacheStaysBounded(t *testing.T) {
	m := mockusers.New(t)
	m.On("GetUserByID", mock.Anything, usersclient.User{}.UserID).Maybe()

	c := New(stubClient{}, time.Minute)
	for i := range maxEntries {
		c.entries[model.UserID(string(rune('a'+i%26))+time.Duration(i).String())] = entry{expiresAt: time.Now().Add(time.Hour)}
	}

	_, err := c.GetUserByID(context.Background(), "someone-new")

	require.NoError(t, err)
	assert.Len(t, c.entries, 1, "a full cache is emptied rather than allowed to grow")
}

type stubClient struct{ usersclient.UserClient }

func (stubClient) GetUserByID(context.Context, model.UserID) (usersclient.User, error) {
	return usersclient.User{Nickname: "x"}, nil
}
