package dao

import (
	"context"
	"time"

	"github.mpi-internal.com/leboncoin/backend-hiring-assessment/ads/internal/cmd/ads-api/domain"
)

// Store reads and writes ads. It is implemented both by the DAO, where every call is its own transaction, and by a Tx opened from it.
type Store interface {
	// CreateAd inserts an ad and returns its generated identifier.
	CreateAd(ctx context.Context, req CreateAdRequest) (domain.AdID, error)
	// GetAdByID returns a single ad, or ErrNotFound.
	GetAdByID(ctx context.Context, id domain.AdID) (domain.Ad, error)
	// SearchAds returns all ads matching the filters.
	SearchAds(ctx context.Context, req SearchAdsRequest) ([]domain.Ad, error)
	// DeleteAd deletes a single ad, or returns ErrNotFound.
	DeleteAd(ctx context.Context, id domain.AdID) error
}

// DAO stores and retrieves ads.
type DAO interface {
	Store
	// Begin opens a transaction. Every call made on the returned Tx is part of it, and the caller must end it with Commit or Rollback.
	Begin(ctx context.Context) (Tx, error)
}

// Tx is a Store scoped to an opened transaction.
type Tx interface {
	Store
	// ClaimImport reserves an idempotency key for the import made in this transaction, and returns false when an import already used it. It waits for any transaction claiming the same key.
	ClaimImport(ctx context.Context, key ImportKey, fingerprint string) (bool, error)
	// GetImport returns the import that used the given key.
	GetImport(ctx context.Context, key ImportKey) (Import, error)
	// SaveImportedAds stores the ads created by the import that claimed the key.
	SaveImportedAds(ctx context.Context, key ImportKey, adIDs []domain.AdID) error
	// LockPublications makes other transactions publishing ads for the same user wait until this one ends. It fails with ErrBusy when the wait is too long.
	LockPublications(ctx context.Context, userID domain.UserID) error
	// ListPublications returns when the user published their latest ads, most recent first. Imported ads are not publications.
	ListPublications(ctx context.Context, req ListPublicationsRequest) ([]time.Time, error)
	// RecordPublication records that the user published an ad.
	RecordPublication(ctx context.Context, userID domain.UserID, adID domain.AdID) error
	// Commit applies every change made through the transaction.
	Commit() error
	// Rollback discards every change made through the transaction. Calling it on an already committed transaction does nothing, so `defer func() { _ = tx.Rollback() }()` is a safe guard.
	Rollback() error
}

// SearchAdsRequest describes an ad search. Nil pointers and empty strings mean "no filter on this field".
type SearchAdsRequest struct {
	OwnerID       domain.UserID
	MinPriceCents int64
	MaxPriceCents int64
	Title         string
}

// CreateAdRequest carries the data needed to create an ad.
type CreateAdRequest struct {
	Title      string
	PriceCents int64
	PhotoURL   string
	OwnerID    domain.UserID
}

// ImportKey identifies a bulk import. Keys are chosen by clients, so they are scoped to their user.
type ImportKey struct {
	UserID         domain.UserID
	IdempotencyKey string
}

// Import is a completed bulk import.
type Import struct {
	// Fingerprint identifies the content of the import.
	Fingerprint string
	AdIDs       []domain.AdID
}

// ListPublicationsRequest describes which publications to return.
type ListPublicationsRequest struct {
	UserID domain.UserID
	// Window is how far to look back.
	Window time.Duration
	// IncludeDeleted also returns the publications whose ad was deleted since.
	IncludeDeleted bool
	Limit          int
}

const (
	// ErrBusy is returned when too many transactions are waiting for the same resource.
	ErrBusy sentinelError = "resource busy"
	// ErrNotFound is returned when no ad matches the requested identifier.
	ErrNotFound sentinelError = "ad not found"
	// ErrUnknownOwner is returned when an ad references a user that does not exist.
	ErrUnknownOwner sentinelError = "unknown owner"
)

type sentinelError string

// Error implements the error interface.
func (e sentinelError) Error() string { return string(e) }
