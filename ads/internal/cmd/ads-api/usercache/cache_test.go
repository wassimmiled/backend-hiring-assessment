package usercache

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	usersclient "github.mpi-internal.com/leboncoin/backend-hiring-assessment/users/pkg"
	mockusers "github.mpi-internal.com/leboncoin/backend-hiring-assessment/users/pkg/mock"
)

func TestGetUserByID(t *testing.T) {
	ctx := context.Background()
	alice := usersclient.User{UserID: "u1", Nickname: "alice"}

	t.Run("serves from cache until the ttl expires", func(t *testing.T) {
		m := mockusers.New(t)
		m.On("GetUserByID", ctx, alice.UserID).Return(alice, nil).Twice()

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

	t.Run("does not cache errors", func(t *testing.T) {
		m := mockusers.New(t)
		boom := errors.New("down")
		m.On("GetUserByID", ctx, alice.UserID).Return(usersclient.User{}, boom).Twice()

		c := New(m, time.Minute)

		for range 2 {
			_, err := c.GetUserByID(ctx, alice.UserID)
			assert.ErrorIs(t, err, boom)
		}
	})
}
