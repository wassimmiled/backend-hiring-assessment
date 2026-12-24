package main

import (
	"context"
	"net/http"

	"github.mpi-internal.com/leboncoin/backend-hiring-assessment/ads/internal/cmd/ads-api/dao/postgres"
	adshttp "github.mpi-internal.com/leboncoin/backend-hiring-assessment/ads/internal/cmd/ads-api/http"
	"github.mpi-internal.com/leboncoin/backend-hiring-assessment/ads/internal/cmd/ads-api/usecase"
	"github.mpi-internal.com/leboncoin/backend-hiring-assessment/ads/internal/cmd/ads-api/usercache"
	"github.mpi-internal.com/leboncoin/backend-hiring-assessment/common/httpserver"
	"github.mpi-internal.com/leboncoin/backend-hiring-assessment/common/middleware"
	usersapi "github.mpi-internal.com/leboncoin/backend-hiring-assessment/users/pkg/api"
)

// prepareDatabase brings the schema up to date and, for local development, loads the sample ads.
func prepareDatabase(ctx context.Context, cfg Config, adDAO *postgres.DAO) error {
	if cfg.MigrateOnStart {
		if err := adDAO.Migrate(ctx); err != nil {
			return err
		}
	}

	if cfg.SeedData {
		return adDAO.Seed(ctx)
	}

	return nil
}

// newRouter wires the layers together: the DAO, the use cases that depend on it and the HTTP routes.
func newRouter(cfg Config, adDAO *postgres.DAO) http.Handler {
	users := usercache.New(usersapi.NewClient(cfg.IdentityURL, cfg.IdentityTimeout), cfg.UserCacheTTL)

	return adshttp.NewRouter(adshttp.Usecases{
		Ready:     adDAO.Ping,
		CreateAd:  usecase.NewCreateAdFunc(adDAO),
		ImportAds: usecase.NewImportAdsFunc(adDAO),
		UpdateAd:  usecase.NewUpdateAdFunc(adDAO),
		DeleteAd:  usecase.NewDeleteAdFunc(adDAO),
		GetAd:     usecase.NewGetAdByIDFunc(adDAO, users),
		ListAds:   usecase.NewListAdsFunc(adDAO),
	})
}

// newHandler surrounds the router with what every request goes through, from the outside in: the request log, the
// metrics, the security headers, CORS and the rate limit.
func newHandler(cfg Config, router http.Handler, metrics *middleware.Metrics) (http.Handler, error) {
	trustedProxies, err := middleware.ParseCIDRs(cfg.TrustedProxies)
	if err != nil {
		return nil, err
	}

	return middleware.RequestLogger(
		metrics.Middleware(
			middleware.SecurityHeaders(
				middleware.CORS(cfg.CORSAllowedOrigins)(
					middleware.RateLimit(cfg.RateLimitRPS, cfg.RateLimitBurst, trustedProxies...)(router),
				),
			),
		),
	), nil
}

// serverOptions turns the configuration into the options of the HTTP server: HTTPS when a certificate and its key are given.
func serverOptions(cfg Config) []httpserver.Option {
	if cfg.TLSCertFile != "" && cfg.TLSKeyFile != "" {
		return []httpserver.Option{httpserver.WithTLS(cfg.TLSCertFile, cfg.TLSKeyFile)}
	}

	return nil
}
