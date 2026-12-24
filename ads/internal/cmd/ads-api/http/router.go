package http

import (
	"context"
	"net/http"

	"github.mpi-internal.com/leboncoin/backend-hiring-assessment/ads/internal/cmd/ads-api/usecase"
	"github.mpi-internal.com/leboncoin/backend-hiring-assessment/common/middleware"
	"github.mpi-internal.com/leboncoin/backend-hiring-assessment/common/problem"
)

// Usecases groups the business functions the HTTP layer depends on.
type Usecases struct {
	ListAds   usecase.ListAdsFunc
	GetAd     usecase.GetAdByIDFunc
	CreateAd  usecase.CreateAdFunc
	ImportAds usecase.ImportAdsFunc
	DeleteAd  usecase.DeleteAdFunc
	UpdateAd  usecase.UpdateAdFunc
	// Ready reports whether the service can serve traffic, typically by checking its dependencies. A nil Ready always succeeds.
	Ready func(ctx context.Context) error
}

// NewRouter wires the routes of the API.
func NewRouter(usecases Usecases) http.Handler {
	mux := http.NewServeMux()

	mux.Handle("GET /ads", handlerListAds(usecases.ListAds))
	mux.Handle("GET /ads/{adID}", handlerGetAd(usecases.GetAd))
	mux.Handle("POST /ads", middleware.RequireAuth(handlerCreateAd(usecases.CreateAd)))
	mux.Handle("PATCH /ads/{adID}", middleware.RequireAuth(handlerUpdateAd(usecases.UpdateAd)))
	mux.Handle("DELETE /ads/{adID}", middleware.RequireAuth(handlerDeleteAd(usecases.DeleteAd)))
	mux.Handle("POST /ads/import", middleware.RequireAuth(handlerImportAds(usecases.ImportAds)))

	mux.Handle("GET /openapi.yaml", handlerOpenAPI())
	mux.Handle("GET /docs", handlerDocs())

	// /health says the process is alive, /ready that it can serve: orchestrators restart on the former and only stop routing traffic on the latter.
	mux.HandleFunc("GET /health", func(rw http.ResponseWriter, _ *http.Request) {
		rw.WriteHeader(http.StatusOK)
	})

	mux.HandleFunc("GET /ready", func(rw http.ResponseWriter, r *http.Request) {
		if usecases.Ready != nil {
			if err := usecases.Ready(r.Context()); err != nil {
				problem.Write(rw, http.StatusServiceUnavailable, "not_ready", "a dependency is unavailable")

				return
			}
		}

		rw.WriteHeader(http.StatusOK)
	})

	return mux
}
