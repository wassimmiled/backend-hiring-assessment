package http

import (
	"errors"
	"net/http"

	adsdao "github.mpi-internal.com/leboncoin/backend-hiring-assessment/ads/internal/cmd/ads-api/dao"
	"github.mpi-internal.com/leboncoin/backend-hiring-assessment/ads/internal/cmd/ads-api/usecase"
	"github.mpi-internal.com/leboncoin/backend-hiring-assessment/common/middleware"
	"github.mpi-internal.com/leboncoin/backend-hiring-assessment/common/problem"
)

func handlerDeleteAd(deleteAd usecase.DeleteAdFunc) http.HandlerFunc {
	return func(rw http.ResponseWriter, r *http.Request) {
		adID, err := adIDFromURL(r)
		if err != nil {
			problem.Write(rw, http.StatusBadRequest, "invalid_ad_id", "the ad id must be a number")

			return
		}

		err = deleteAd(r.Context(), adID, middleware.UserIDFromRequest(r))

		switch {
		case err == nil:
			rw.WriteHeader(http.StatusNoContent)
		case errors.Is(err, adsdao.ErrNotFound):
			problem.Write(rw, http.StatusNotFound, "ad_not_found", "no such ad")
		default:
			problem.Write(rw, http.StatusInternalServerError, "internal_error", "unexpected error")
		}
	}
}
