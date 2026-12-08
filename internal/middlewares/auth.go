package middlewares

import (
	"context"
	"net/http"
	"strings"

	"github.com/AdventurerAmer/shortner/internal/apps/web"
	"github.com/AdventurerAmer/shortner/internal/core/services/auth"
	"github.com/google/uuid"
)

type userIdContextKey struct{}

func UserIdFromContext(ctx context.Context) uuid.UUID {
	userId, _ := ctx.Value(userIdContextKey{}).(uuid.UUID)
	return userId
}

func Authed(verifier *auth.Verifier) web.Middleware {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			prefix := "Bearer "
			authHeader := r.Header.Get("Authorization")
			if authHeader == "" || !strings.HasPrefix(authHeader, prefix) {
				web.WriteJSON(map[string]any{"message": "invalid authorization header"}, http.StatusUnauthorized, w)
				return
			}
			tokenStr := strings.TrimPrefix(authHeader, prefix)

			user, err := verifier.Verify(tokenStr)
			if err != nil {
				web.WriteJSON(map[string]any{"message": "invalid or expired token"}, http.StatusUnauthorized, w)
				return
			}

			dctx := context.WithValue(r.Context(), userIdContextKey{}, user.Id)

			next.ServeHTTP(w, r.WithContext(dctx))
		})
	}
}
