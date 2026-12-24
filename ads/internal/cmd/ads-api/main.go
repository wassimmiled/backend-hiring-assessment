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
	"github.mpi-internal.com/leboncoin/backend-hiring-assessment/common/middleware"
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

	adDAO, err := postgres.New(ctx, cfg.DatabaseURL, postgres.WithPool(cfg.DBMaxOpenConns, cfg.DBMaxIdleConns))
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

	if cfg.MigrateOnStart {
		if err := adDAO.Migrate(ctx); err != nil {
			return err
		}
	}

	if cfg.SeedData {
		if err := adDAO.Seed(ctx); err != nil {
			return err
		}
	}

	ctx, cancel := context.WithCancel(ctx)
	defer cancel()

	go runPurge(ctx, adDAO, cfg.PurgeInterval, usecase.PublicationWindow, cfg.ImportKeyRetention, cfg.DeletedAdRetention)

	router := http.NewRouter(http.Usecases{
		Ready:     adDAO.Ping,
		CreateAd:  usecase.NewCreateAdFunc(adDAO),
		ImportAds: usecase.NewImportAdsFunc(adDAO),
		UpdateAd:  usecase.NewUpdateAdFunc(adDAO),
		DeleteAd:  usecase.NewDeleteAdFunc(adDAO),
		GetAd:     usecase.NewGetAdByIDFunc(adDAO, userClient),
		ListAds:   usecase.NewListAdsFunc(adDAO),
	})

	trustedProxies, err := middleware.ParseCIDRs(cfg.TrustedProxies)
	if err != nil {
		return err
	}

	registry := newRegistry(adDAO.DB())
	metrics := middleware.NewMetrics(registry)

	go serveMetrics(ctx, cfg.MetricsAddr, registry)

	handler := middleware.RequestLogger(
		metrics.Middleware(
			middleware.SecurityHeaders(
				middleware.CORS(cfg.CORSAllowedOrigins)(
					middleware.RateLimit(cfg.RateLimitRPS, cfg.RateLimitBurst, trustedProxies...)(router),
				),
			),
		),
	)

	var serverOptions []httpserver.Option
	if cfg.TLSCertFile != "" && cfg.TLSKeyFile != "" {
		serverOptions = append(serverOptions, httpserver.WithTLS(cfg.TLSCertFile, cfg.TLSKeyFile))
	}

	return httpserver.Run(ctx, cfg.HTTPAddr, handler, serverOptions...)
}
