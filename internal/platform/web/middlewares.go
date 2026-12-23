package web

import (
	"context"
	"fmt"
	"log/slog"
	"net/http"
	"runtime/debug"
	"strconv"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/prometheus/client_golang/prometheus"
	"github.com/prometheus/client_golang/prometheus/promauto"

	"github.com/AdventurerAmer/shortner/internal/core/services/auth"
	"go.opentelemetry.io/contrib/instrumentation/net/http/otelhttp"
	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/trace"
)

type Handler func(w http.ResponseWriter, r *http.Request) error

func (fn Handler) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	if err := fn(w, r); err != nil {
		WriteError(err, w, r)
	}
}

type Middleware func(next http.Handler) http.Handler

var requestDuration = promauto.NewHistogramVec(prometheus.HistogramOpts{
	Name: "http_request_duration_seconds",
	Help: "How long HTTP requests took, by method, route and status code.",
	// A millisecond to ten seconds: every timeout we have is shorter.
	Buckets: []float64{.001, .0025, .005, .01, .025, .05, .1, .25, .5, 1, 2.5, 5, 10},
}, []string{"method", "route", "code"})

type routeKey struct{}

// Routes wraps a ServeMux, and tells Observe which pattern matched, like
// /v1/wallets/{id}. With a mux inside a mux, the innermost one wins.
func Routes() Middleware {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			next.ServeHTTP(w, r) // which sets r.Pattern
			route, ok := r.Context().Value(routeKey{}).(*string)
			if i := strings.Index(r.Pattern, "/"); ok && *route == "" && i >= 0 {
				*route = r.Pattern[i:] // without the method
			}
		})
	}
}

func Observe(opts ...otelhttp.Option) Middleware {
	opts = append(opts, otelhttp.WithFilter(func(r *http.Request) bool { return !quiet(r) }))
	traced := otelhttp.NewMiddleware("http", opts...)
	return func(next http.Handler) http.Handler {
		return traced(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if quiet(r) {
				next.ServeHTTP(w, r)
				return
			}
			start := time.Now()
			route := new(string)
			rec := &statusRecorder{ResponseWriter: w}
			next.ServeHTTP(rec, r.WithContext(context.WithValue(r.Context(), routeKey{}, route)))

			// Label by route, never by path: /v1/wallets/{id} is one series,
			if *route == "" {
				*route = "unmatched"
			}
			if rec.status == 0 {
				rec.status = http.StatusOK
			}
			span := trace.SpanFromContext(r.Context())
			span.SetName(r.Method + " " + *route)
			span.SetAttributes(attribute.String("http.route", *route))
			requestDuration.WithLabelValues(r.Method, *route, strconv.Itoa(rec.status)).
				Observe(time.Since(start).Seconds())
		}))
	}
}

func Recover(env string) Middleware {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			defer func() {
				if rec := recover(); rec != nil {
					err := fmt.Errorf("%+v", rec)
					if env == "producation" {
						slog.ErrorContext(r.Context(), "recovered from panic", "error", err)
					} else {
						stackTrace := string(debug.Stack())
						slog.ErrorContext(r.Context(), "recovered from panic", "error", err, "stack-trace", stackTrace)
					}

					WriteError(err, w, r)
				}
			}()

			next.ServeHTTP(w, r)
		})
	}
}

func Timeout(timeout time.Duration) Middleware {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			dctx, cancel := context.WithTimeout(r.Context(), timeout)
			defer cancel()
			next.ServeHTTP(w, r.WithContext(dctx))
		})
	}
}

type statusRecorder struct {
	http.ResponseWriter
	status int
}

func (r *statusRecorder) WriteHeader(code int) {
	r.status = code
	r.ResponseWriter.WriteHeader(code)
}

func Logging() Middleware {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			start := time.Now()

			rec := &statusRecorder{ResponseWriter: w, status: http.StatusOK}
			next.ServeHTTP(rec, r)

			latency := fmt.Sprintf("%dms", time.Since(start).Milliseconds())

			slog.InfoContext(
				r.Context(),
				"HTTP Request Processed",
				"method", r.Method,
				"path", r.URL.Path,
				"status-code", rec.status,
				"status", http.StatusText(rec.status),
				"latency", latency,
			)
		})
	}
}

type userIdCtxKey struct{}

func UserId(ctx context.Context) uuid.UUID {
	userId, _ := ctx.Value(userIdCtxKey{}).(uuid.UUID)
	return userId
}

func Authed(verifier *auth.Verifier) Middleware {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			prefix := "Bearer "
			authHeader := r.Header.Get("Authorization")
			if authHeader == "" || !strings.HasPrefix(authHeader, prefix) {
				WriteJSON(map[string]any{"message": "invalid authorization header"}, http.StatusUnauthorized, w)
				return
			}
			tokenStr := strings.TrimPrefix(authHeader, prefix)

			user, err := verifier.Verify(tokenStr)
			if err != nil {
				WriteJSON(map[string]any{"message": "invalid or expired token"}, http.StatusUnauthorized, w)
				return
			}

			dctx := context.WithValue(r.Context(), userIdCtxKey{}, user.Id)

			next.ServeHTTP(w, r.WithContext(dctx))
		})
	}
}

func quiet(r *http.Request) bool {
	switch r.URL.Path {
	case "/healthz", "/readyz", "/metrics":
		return true
	}
	return false
}
