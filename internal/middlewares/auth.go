package middlewares

import (
	"context"
	"net/http"
	"strings"

	"github.com/AdventurerAmer/shortner/internal/apps/web"
	"github.com/AdventurerAmer/shortner/internal/core/ports"
)

type userIdContextKey struct{}

func UserIdFromContext(ctx context.Context) string {
	userId, _ := ctx.Value(userIdContextKey{}).(string)
	return userId
}

func NewAuth(auth ports.AuthService) web.Middleware {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			prefix := "Bearer "
			authHeader := r.Header.Get("Authorization")
			if authHeader == "" || !strings.HasPrefix(authHeader, prefix) {
				web.WriteJSON(map[string]any{"message": "invalid authorization header"}, http.StatusUnauthorized, w)
				return
			}
			tokenStr := strings.TrimPrefix(authHeader, prefix)

			resp, err := auth.VerifyToken(r.Context(), ports.VerifyTokenRequest{Token: tokenStr})
			if err != nil {
				web.WriteJSON(map[string]any{"message": err.Error()}, http.StatusUnauthorized, w)
				return
			}

			userId := resp.UserId
			dctx := context.WithValue(r.Context(), userIdContextKey{}, userId)
			next.ServeHTTP(w, r.WithContext(dctx))
		})
	}
}
