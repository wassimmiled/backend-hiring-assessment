package middleware

import (
	"context"
	"net/http"
	"regexp"
	"strings"

	"github.mpi-internal.com/leboncoin/backend-hiring-assessment/common/model"
	"github.mpi-internal.com/leboncoin/backend-hiring-assessment/common/problem"
)

type contextKey string

const contextKeyUserID contextKey = "user_id"

// UserIDFromHeader extracts the user ID from the Authorization header. Returns an empty string if the header is absent.
//
// Deprecated: use UserIDFromRequest instead. A handler reading the header itself returns whatever the caller sent, and silently yields an empty user ID the day its route is no longer wrapped in RequireAuth.
func UserIDFromHeader(r *http.Request) model.UserID {
	return model.UserID(strings.TrimSpace(r.Header.Get("Authorization")))
}

// uuidPattern is the canonical textual form of a UUID. Users are identified by UUIDs, anything else would fail deep in the database.
var uuidPattern = regexp.MustCompile(`^[0-9a-fA-F]{8}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{12}$`)

// RequireAuth rejects requests that do not carry a valid user ID (a UUID) in the Authorization header and makes the authenticated user available to the handler through the request context. The ID is normalized to lower case so that one user always has a single identity.
func RequireAuth(next http.Handler) http.Handler {
	return http.HandlerFunc(func(rw http.ResponseWriter, r *http.Request) {
		userID := UserIDFromHeader(r)
		if !uuidPattern.MatchString(userID.String()) {
			problem.Write(rw, http.StatusUnauthorized, "unauthorized", "the Authorization header must carry a user id (UUID)")

			return
		}

		userID = model.UserID(strings.ToLower(userID.String()))

		next.ServeHTTP(rw, r.WithContext(context.WithValue(r.Context(), contextKeyUserID, userID)))
	})
}

// UserIDFromRequest returns the authenticated user set by RequireAuth.
func UserIDFromRequest(r *http.Request) model.UserID {
	userID, _ := r.Context().Value(contextKeyUserID).(model.UserID)

	return userID
}
