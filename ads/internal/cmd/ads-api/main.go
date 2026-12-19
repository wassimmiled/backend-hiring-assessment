package main

import (
	"context"
	"log/slog"
	"os"

	"github.mpi-internal.com/leboncoin/backend-hiring-assessment/ads/internal/cmd/ads-api/dao/postgres"
	"github.mpi-internal.com/leboncoin/backend-hiring-assessment/ads/internal/cmd/ads-api/http"
	"github.mpi-internal.com/leboncoin/backend-hiring-assessment/ads/internal/cmd/ads-api/usecase"
	"github.mpi-internal.com/leboncoin/backend-hiring-assessment/ads/internal/cmd/ads-api/usercache"
	"github.mpi-internal.com/leboncoin/backend-hiring-assessment/common/httpserver"
	usersapi "github.mpi-internal.com/leboncoin/backend-hiring-assessment/users/pkg/api"
)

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

	userClient := usercache.New(
		usersapi.NewClient(cfg.IdentityURL, cfg.IdentityTimeout),
		cfg.UserCacheTTL,
	)

	router := http.NewRouter(http.Usecases{
		CreateAd:  usecase.NewCreateAdFunc(adDAO),
		ImportAds: usecase.NewImportAdsFunc(adDAO),
		DeleteAd:  usecase.NewDeleteAdFunc(adDAO),
		GetAd:     usecase.NewGetAdByIDFunc(adDAO, userClient),
		ListAds:   usecase.NewListAdsFunc(adDAO),
	})

	return httpserver.Run(ctx, cfg.HTTPAddr, router)
}
