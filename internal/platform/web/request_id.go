package web

import (
	"context"
	"crypto/rand"
	"log/slog"
	"net/http"

	"github.com/AdventurerAmer/shortner/logging"
)

const RequestIdHeader = "X-Request-ID"

func RequestId() Middleware {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			ctx, id := WithRequestId(r.Context(), r.Header.Get(RequestIdHeader))
			r.Header.Set(RequestIdHeader, id)
			next.ServeHTTP(w, r.WithContext(ctx))
		})
	}
}

type requestIdCtxKey struct{}

func WithRequestId(ctx context.Context, id string) (context.Context, string) {
	if !validRequestId(id) {
		id = rand.Text()
	}
	ctx = context.WithValue(ctx, requestIdCtxKey{}, id)
	return logging.With(ctx, slog.String("request_id", id)), id
}

func RequestIDFrom(ctx context.Context) string {
	id, _ := ctx.Value(requestIdCtxKey{}).(string)
	return id
}

func validRequestId(id string) bool {
	if id == "" || len(id) > 64 {
		return false
	}
	for _, c := range id {
		switch {
		case c >= 'a' && c <= 'z', c >= 'A' && c <= 'Z', c >= '0' && c <= '9', c == '_', c == '-':
		default:
			return false
		}
	}
	return true
}
