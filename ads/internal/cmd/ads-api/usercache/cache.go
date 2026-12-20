// Package usercache keeps the users returned by the user service in memory, so that reading an ad rarely needs a call to it.
package usercache

import (
	"container/list"
	"context"
	"errors"
	"log/slog"
	"sync"
	"time"

	"golang.org/x/sync/singleflight"

	"github.mpi-internal.com/leboncoin/backend-hiring-assessment/common/model"
	usersclient "github.mpi-internal.com/leboncoin/backend-hiring-assessment/users/pkg"
	"github.mpi-internal.com/leboncoin/backend-hiring-assessment/users/pkg/api"
)

// Options tells how the cache behaves.
type Options struct {
	// Size is the maximum number of users kept. When it is reached, the least recently read one is dropped.
	Size int
	// TTL is how long a user, or the fact that it does not exist, is kept.
	TTL time.Duration
	// ErrorTTL is how long a failure is kept, so that a user service that is down is not called again on every read.
	ErrorTTL time.Duration
	// Timeout bounds every call to the user service.
	Timeout time.Duration
}

// Cache is a UserClient that answers GetUserByID from memory when it can, and calls the user service otherwise.
// Simultaneous reads of the same missing user share a single call.
type Cache struct {
	next    usersclient.UserClient
	options Options
	now     func() time.Time
	calls   singleflight.Group

	mu      sync.Mutex
	entries map[model.UserID]*list.Element
	// order holds the entries from the most recently read, at the front, to the least recently read, at the back.
	order *list.List
}

type entry struct {
	userID    model.UserID
	user      usersclient.User
	err       error
	expiresAt time.Time
}

var _ usersclient.UserClient = (*Cache)(nil)

// New returns a cache in front of the given client.
func New(next usersclient.UserClient, options Options) *Cache {
	options.Size = max(options.Size, 1)

	return &Cache{
		next:    next,
		options: options,
		now:     time.Now,
		entries: make(map[model.UserID]*list.Element),
		order:   list.New(),
	}
}

// ListUsers is not cached: it always calls the user service.
func (c *Cache) ListUsers(ctx context.Context) ([]usersclient.User, error) {
	return c.next.ListUsers(ctx)
}

// GetUserByID returns the user from memory, or calls the user service when it is missing or expired.
func (c *Cache) GetUserByID(ctx context.Context, userID model.UserID) (usersclient.User, error) {
	if found, ok := c.get(userID); ok {
		return found.user, found.err
	}

	result := c.calls.DoChan(userID.String(), func() (any, error) {
		return c.fetch(ctx, userID), nil
	})

	select {
	case r := <-result:
		fetched, _ := r.Val.(entry)

		return fetched.user, fetched.err
	case <-ctx.Done():
		return usersclient.User{}, ctx.Err()
	}
}

// fetch calls the user service and keeps its answer. A failure is logged here, once per call, and not on every read
// that then gets it from memory. Other callers may be waiting for the same answer, so the call is not cancelled when
// the caller that started it goes away: it only stops after the timeout.
func (c *Cache) fetch(ctx context.Context, userID model.UserID) entry {
	ctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), c.options.Timeout)
	defer cancel()

	user, err := c.next.GetUserByID(ctx, userID)

	ttl := c.options.TTL
	if err != nil {
		slog.WarnContext(ctx, "unable to get user from the user service", "user_id", userID, "error", err)

		if !errors.Is(err, api.ErrNotFound) {
			ttl = c.options.ErrorTTL
		}
	}

	fetched := entry{userID: userID, user: user, err: err, expiresAt: c.now().Add(ttl)}
	c.put(fetched)

	return fetched
}

func (c *Cache) get(userID model.UserID) (entry, bool) {
	c.mu.Lock()
	defer c.mu.Unlock()

	element, ok := c.entries[userID]
	if !ok {
		return entry{}, false
	}

	found, _ := element.Value.(entry)
	if !c.now().Before(found.expiresAt) {
		c.order.Remove(element)
		delete(c.entries, userID)

		return entry{}, false
	}

	c.order.MoveToFront(element)

	return found, true
}

func (c *Cache) put(e entry) {
	c.mu.Lock()
	defer c.mu.Unlock()

	if element, ok := c.entries[e.userID]; ok {
		element.Value = e
		c.order.MoveToFront(element)

		return
	}

	c.entries[e.userID] = c.order.PushFront(e)

	for c.order.Len() > c.options.Size {
		oldest := c.order.Back()
		c.order.Remove(oldest)

		dropped, _ := oldest.Value.(entry)
		delete(c.entries, dropped.userID)
	}
}
