package http

import (
	"net/http"

	"github.mpi-internal.com/leboncoin/backend-hiring-assessment/ads/internal/cmd/ads-api/usecase"
	"github.mpi-internal.com/leboncoin/backend-hiring-assessment/common/middleware"
)

func handlerDeleteAd(deleteAd usecase.DeleteAdFunc) http.HandlerFunc {
	return func(rw http.ResponseWriter, r *http.Request) {
		adID, err := requireAdID(r)
		if err != nil {
			writeError(rw, err)
			return
		}

		if err := deleteAd(r.Context(), adID, middleware.UserIDFromRequest(r)); err != nil {
			writeError(rw, err)
			return
		}

		rw.WriteHeader(http.StatusNoContent)
	}
}
