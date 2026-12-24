package main

import (
	"context"
	"log/slog"
	"os"

	"github.mpi-internal.com/leboncoin/backend-hiring-assessment/ads/internal/cmd/ads-api/dao/postgres"
	"github.mpi-internal.com/leboncoin/backend-hiring-assessment/ads/internal/cmd/ads-api/usecase"
	"github.mpi-internal.com/leboncoin/backend-hiring-assessment/common/httpserver"
	"github.mpi-internal.com/leboncoin/backend-hiring-assessment/common/middleware"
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

	if err := prepareDatabase(ctx, cfg, adDAO); err != nil {
		return err
	}

	// Everything started below stops with this context.
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()

	go runPurge(ctx, adDAO, cfg.PurgeInterval, usecase.PublicationWindow, cfg.ImportKeyRetention, cfg.DeletedAdRetention)

	registry := newRegistry(adDAO.DB())

	go serveMetrics(ctx, cfg.MetricsAddr, registry)

	handler, err := newHandler(cfg, newRouter(cfg, adDAO), middleware.NewMetrics(registry))
	if err != nil {
		return err
	}

	return httpserver.Run(ctx, cfg.HTTPAddr, handler, serverOptions(cfg)...)
}
