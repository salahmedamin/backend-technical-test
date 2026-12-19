package main

import (
	"os"
	"strconv"
	"time"
)

// Config holds everything the API needs to start.
type Config struct {
	// HTTPAddr is the address the API listens on, for example ":8080".
	HTTPAddr string
	// DatabaseURL is the PostgreSQL connection string.
	DatabaseURL string
	// IdentityURL is the base URL of the identity service.
	IdentityURL string
	// IdentityTimeout bounds every call to the identity service.
	IdentityTimeout time.Duration
	// UserCacheSize is the maximum number of users whose nickname is kept in memory.
	UserCacheSize int
	// UserCacheTTL is how long a nickname is kept in memory before the identity service is asked again.
	UserCacheTTL time.Duration
	// QuotaCountDeletedAds tells whether a deleted ad still counts in the publication quota of its owner.
	QuotaCountDeletedAds bool
}

// Load reads the configuration from the environment.
func Load() Config {
	return Config{
		HTTPAddr:             text("HTTP_ADDR", ":8080"),
		DatabaseURL:          text("DATABASE_URL", "postgres://ads:ads@localhost:5432/ads?sslmode=disable"),
		IdentityURL:          text("IDENTITY_URL", "http://localhost:8081"),
		IdentityTimeout:      duration("IDENTITY_TIMEOUT", 500*time.Millisecond),
		UserCacheSize:        integer("USER_CACHE_SIZE", 1000),
		UserCacheTTL:         duration("USER_CACHE_TTL", 5*time.Minute),
		QuotaCountDeletedAds: boolean("QUOTA_COUNT_DELETED_ADS", true),
	}
}

func text(name, fallback string) string {
	if value := os.Getenv(name); value != "" {
		return value
	}

	return fallback
}

func duration(name string, fallback time.Duration) time.Duration {
	value, err := time.ParseDuration(os.Getenv(name))
	if err != nil {
		return fallback
	}

	return value
}

func boolean(name string, fallback bool) bool {
	value, err := strconv.ParseBool(os.Getenv(name))
	if err != nil {
		return fallback
	}

	return value
}

func integer(name string, fallback int) int {
	value, err := strconv.Atoi(os.Getenv(name))
	if err != nil || value < 1 {
		return fallback
	}

	return value
}
