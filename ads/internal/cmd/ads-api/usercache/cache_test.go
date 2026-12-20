package usercache

import (
	"context"
	"errors"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"github.mpi-internal.com/leboncoin/backend-hiring-assessment/common/model"
	usersclient "github.mpi-internal.com/leboncoin/backend-hiring-assessment/users/pkg"
	"github.mpi-internal.com/leboncoin/backend-hiring-assessment/users/pkg/api"
	usersmock "github.mpi-internal.com/leboncoin/backend-hiring-assessment/users/pkg/mock"
)

// fakeClient answers GetUserByID with getUser and counts the calls.
type fakeClient struct {
	usersclient.UserClient

	calls   atomic.Int32
	getUser func(ctx context.Context, userID model.UserID) (usersclient.User, error)
}

func (f *fakeClient) GetUserByID(ctx context.Context, userID model.UserID) (usersclient.User, error) {
	f.calls.Add(1)

	return f.getUser(ctx, userID)
}

// nickname answers with a user whose nickname is its ID.
func nickname(_ context.Context, userID model.UserID) (usersclient.User, error) {
	return usersclient.User{UserID: userID, Nickname: "nick-" + userID.String()}, nil
}

// clock is a fake time that only moves when the test says so.
type clock struct{ current time.Time }

func (c *clock) now() time.Time { return c.current }

func (c *clock) advance(d time.Duration) { c.current = c.current.Add(d) }

var options = Options{Size: 3, TTL: 5 * time.Minute, ErrorTTL: 5 * time.Second, Timeout: time.Second}

func newCache(client usersclient.UserClient) (*Cache, *clock) {
	cache := New(client, options)
	fakeClock := &clock{current: time.Date(2024, 6, 1, 12, 0, 0, 0, time.UTC)}
	cache.now = fakeClock.now

	return cache, fakeClock
}

func TestCache_GetUserByID(t *testing.T) {
	ctx := context.Background()

	t.Run("calls the user service once and then answers from memory", func(t *testing.T) {
		client := &fakeClient{getUser: nickname}
		cache, _ := newCache(client)

		for range 3 {
			user, err := cache.GetUserByID(ctx, "u1")

			require.NoError(t, err)
			assert.Equal(t, usersclient.User{UserID: "u1", Nickname: "nick-u1"}, user)
		}
		assert.EqualValues(t, 1, client.calls.Load())
	})

	t.Run("calls the user service again once the TTL is over", func(t *testing.T) {
		client := &fakeClient{getUser: nickname}
		cache, fakeClock := newCache(client)

		_, _ = cache.GetUserByID(ctx, "u1")
		fakeClock.advance(options.TTL - time.Second)
		_, _ = cache.GetUserByID(ctx, "u1")
		assert.EqualValues(t, 1, client.calls.Load(), "still fresh")

		fakeClock.advance(time.Second)
		_, _ = cache.GetUserByID(ctx, "u1")
		assert.EqualValues(t, 2, client.calls.Load(), "expired")
	})

	t.Run("keeps an unknown user for the whole TTL", func(t *testing.T) {
		client := &fakeClient{getUser: func(context.Context, model.UserID) (usersclient.User, error) {
			return usersclient.User{}, api.ErrNotFound
		}}
		cache, fakeClock := newCache(client)

		_, err := cache.GetUserByID(ctx, "u1")
		require.ErrorIs(t, err, api.ErrNotFound)

		fakeClock.advance(options.TTL - time.Second)
		_, err = cache.GetUserByID(ctx, "u1")
		require.ErrorIs(t, err, api.ErrNotFound)
		assert.EqualValues(t, 1, client.calls.Load())
	})

	t.Run("keeps a failure only for the error TTL", func(t *testing.T) {
		serviceDown := errors.New("connection refused")
		client := &fakeClient{getUser: func(context.Context, model.UserID) (usersclient.User, error) {
			return usersclient.User{}, serviceDown
		}}
		cache, fakeClock := newCache(client)

		_, err := cache.GetUserByID(ctx, "u1")
		require.ErrorIs(t, err, serviceDown)

		fakeClock.advance(options.ErrorTTL - time.Second)
		_, err = cache.GetUserByID(ctx, "u1")
		require.ErrorIs(t, err, serviceDown)
		assert.EqualValues(t, 1, client.calls.Load(), "the service is not called again right away")

		fakeClock.advance(time.Second)
		client.getUser = nickname
		user, err := cache.GetUserByID(ctx, "u1")
		require.NoError(t, err)
		assert.Equal(t, "nick-u1", user.Nickname)
		assert.EqualValues(t, 2, client.calls.Load())
	})

	t.Run("drops the least recently read user when full", func(t *testing.T) {
		client := &fakeClient{getUser: nickname}
		cache, _ := newCache(client)

		for _, id := range []model.UserID{"u1", "u2", "u3", "u1", "u4"} {
			_, _ = cache.GetUserByID(ctx, id)
		}
		assert.EqualValues(t, 4, client.calls.Load())

		for _, id := range []model.UserID{"u1", "u3", "u4"} {
			_, _ = cache.GetUserByID(ctx, id)
		}
		assert.EqualValues(t, 4, client.calls.Load(), "u1, u3 and u4 are still kept")

		_, _ = cache.GetUserByID(ctx, "u2")
		assert.EqualValues(t, 5, client.calls.Load(), "u2 was dropped")
		assert.Len(t, cache.entries, options.Size)
	})

	t.Run("simultaneous reads of a missing user share a single call", func(t *testing.T) {
		started, release := make(chan struct{}), make(chan struct{})
		client := &fakeClient{getUser: func(ctx context.Context, userID model.UserID) (usersclient.User, error) {
			close(started)
			<-release

			return nickname(ctx, userID)
		}}
		cache, _ := newCache(client)

		var wg sync.WaitGroup
		nicknames := make([]string, 20)
		for i := range nicknames {
			wg.Go(func() {
				user, err := cache.GetUserByID(ctx, "u1")
				assert.NoError(t, err)
				nicknames[i] = user.Nickname
			})
		}
		<-started
		time.Sleep(20 * time.Millisecond) // lets the other readers join the call in progress
		close(release)
		wg.Wait()

		assert.EqualValues(t, 1, client.calls.Load())
		for _, got := range nicknames {
			assert.Equal(t, "nick-u1", got)
		}
	})

	t.Run("a caller leaving does not cancel the call for the others", func(t *testing.T) {
		release := make(chan struct{})
		var callErr error
		client := &fakeClient{getUser: func(ctx context.Context, userID model.UserID) (usersclient.User, error) {
			<-release
			callErr = ctx.Err()

			return nickname(ctx, userID)
		}}
		cache, _ := newCache(client)

		leaving, leave := context.WithCancel(ctx)
		done := make(chan error)
		go func() {
			_, err := cache.GetUserByID(leaving, "u1")
			done <- err
		}()
		leave()
		require.ErrorIs(t, <-done, context.Canceled)

		close(release)
		user, err := cache.GetUserByID(ctx, "u1")

		require.NoError(t, err)
		assert.Equal(t, "nick-u1", user.Nickname)
		assert.NoError(t, callErr)
		assert.EqualValues(t, 1, client.calls.Load())
	})

	t.Run("bounds the call with the timeout", func(t *testing.T) {
		client := &fakeClient{getUser: func(ctx context.Context, _ model.UserID) (usersclient.User, error) {
			deadline, ok := ctx.Deadline()
			assert.True(t, ok)
			assert.WithinDuration(t, time.Now().Add(options.Timeout), deadline, 100*time.Millisecond)

			return usersclient.User{}, nil
		}}
		cache, _ := newCache(client)

		_, _ = cache.GetUserByID(ctx, "u1")
		assert.EqualValues(t, 1, client.calls.Load())
	})
}

func TestCache_ListUsers(t *testing.T) {
	ctx := context.Background()
	m := usersmock.New(t)
	want := []usersclient.User{{UserID: "u1", Nickname: "alice"}}
	m.On("ListUsers", ctx).Return(want, nil).Twice()

	cache := New(m, options)
	for range 2 {
		got, err := cache.ListUsers(ctx)

		require.NoError(t, err)
		assert.Equal(t, want, got)
	}
}
