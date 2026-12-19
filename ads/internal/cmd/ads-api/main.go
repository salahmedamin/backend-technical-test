package main

import (
	"context"
	"log/slog"
	"os"
	"time"

	"github.mpi-internal.com/leboncoin/backend-hiring-assessment/ads/internal/cmd/ads-api/dao/postgres"
	"github.mpi-internal.com/leboncoin/backend-hiring-assessment/ads/internal/cmd/ads-api/http"
	"github.mpi-internal.com/leboncoin/backend-hiring-assessment/ads/internal/cmd/ads-api/usecase"
	"github.mpi-internal.com/leboncoin/backend-hiring-assessment/ads/internal/cmd/ads-api/usercache"
	"github.mpi-internal.com/leboncoin/backend-hiring-assessment/common/httpserver"
	usersapi "github.mpi-internal.com/leboncoin/backend-hiring-assessment/users/pkg/api"
)

// userErrorTTL is how long a failed call to the user service is remembered, so that a service that is down is not
// called again on every ad read.
const userErrorTTL = 5 * time.Second

func main() {
	if err := run(); err != nil {
		slog.Error("api stopped", "error", err)
		os.Exit(1)
	}
}

func run() error {
	ctx := context.Background()
	cfg := Load()

	adDAO, err := postgres.New(ctx, cfg.DatabaseURL)
	if err != nil {
		return err
	}
	defer func() {
		if err := adDAO.Close(); err != nil {
			slog.Error("unable to close the database", "error", err)
		}
	}()

	users := usercache.New(usersapi.NewClient(cfg.IdentityURL, cfg.IdentityTimeout), usercache.Options{
		Size:     cfg.UserCacheSize,
		TTL:      cfg.UserCacheTTL,
		ErrorTTL: userErrorTTL,
		Timeout:  cfg.IdentityTimeout,
	})

	router := http.NewRouter(http.Usecases{
		CreateAd:  usecase.NewCreateAdFunc(adDAO, usecase.QuotaOptions{CountDeletedAds: cfg.QuotaCountDeletedAds}),
		DeleteAd:  usecase.NewDeleteAdFunc(adDAO),
		GetAd:     usecase.NewGetAdByIDFunc(adDAO, users),
		ImportAds: usecase.NewImportAdsFunc(adDAO),
		ListAds:   usecase.NewListAdsFunc(adDAO),
	})

	return httpserver.Run(ctx, cfg.HTTPAddr, router)
}
