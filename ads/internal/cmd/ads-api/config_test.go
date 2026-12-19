package main

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
)

func TestLoad_QuotaCountDeletedAds(t *testing.T) {
	for value, want := range map[string]bool{
		"":        true,
		"true":    true,
		"false":   false,
		"0":       false,
		"invalid": true,
	} {
		t.Setenv("QUOTA_COUNT_DELETED_ADS", value)
		assert.Equal(t, want, Load().QuotaCountDeletedAds, "value %q", value)
	}
}

func TestLoad_UserCache(t *testing.T) {
	t.Run("defaults", func(t *testing.T) {
		cfg := Load()

		assert.Equal(t, 500*time.Millisecond, cfg.IdentityTimeout)
		assert.Equal(t, 1000, cfg.UserCacheSize)
		assert.Equal(t, 5*time.Minute, cfg.UserCacheTTL)
	})

	t.Run("from the environment", func(t *testing.T) {
		t.Setenv("IDENTITY_TIMEOUT", "1s")
		t.Setenv("USER_CACHE_SIZE", "50")
		t.Setenv("USER_CACHE_TTL", "1m")
		cfg := Load()

		assert.Equal(t, time.Second, cfg.IdentityTimeout)
		assert.Equal(t, 50, cfg.UserCacheSize)
		assert.Equal(t, time.Minute, cfg.UserCacheTTL)
	})

	t.Run("an invalid size falls back to the default", func(t *testing.T) {
		for _, value := range []string{"abc", "0", "-5"} {
			t.Setenv("USER_CACHE_SIZE", value)
			assert.Equal(t, 1000, Load().UserCacheSize, "value %q", value)
		}
	})
}
