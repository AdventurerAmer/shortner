package web

import (
	"context"
	"fmt"
	"log/slog"
	"net/http"
	"runtime/debug"
	"strings"
	"time"

	"github.com/google/uuid"

	"github.com/AdventurerAmer/shortner/config"
	"github.com/AdventurerAmer/shortner/internal/core/services/auth"
	"github.com/AdventurerAmer/shortner/internal/platform/telemetry"
	"github.com/AdventurerAmer/shortner/logging"
	"go.opentelemetry.io/otel"
	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/codes"
	"go.opentelemetry.io/otel/metric"
	"go.opentelemetry.io/otel/propagation"
	semconv "go.opentelemetry.io/otel/semconv/v1.24.0"
)

type Handler func(w http.ResponseWriter, r *http.Request) error

func (f Handler) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	if err := f(w, r); err != nil {
		WriteError(err, w, r)
	}
}

type Middleware func(next http.Handler) http.Handler

func Trace() Middleware {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			ctx := otel.GetTextMapPropagator().Extract(
				r.Context(),
				propagation.HeaderCarrier(r.Header),
			)

			spanName := fmt.Sprintf("%s %s", r.Method, r.URL.Path)

			sctx, span := telemetry.NewSpan(ctx, spanName, semconv.HTTPMethodKey.String(r.Method),
				semconv.HTTPTargetKey.String(r.URL.Path),
				semconv.HTTPSchemeKey.String(r.URL.Scheme),
				semconv.NetHostNameKey.String(r.Host),
				attribute.String("http.user_agent", r.UserAgent()))
			defer span.End()

			rw := &responseWriter{ResponseWriter: w, statusCode: http.StatusOK}

			traceId := telemetry.GetTraceId(sctx)
			logger := logging.Get(sctx).With(slog.String("correlationId", traceId.String()))
			dctx := logging.Set(sctx, logger)

			next.ServeHTTP(rw, r.WithContext(dctx))

			span.SetAttributes(semconv.HTTPStatusCodeKey.Int(rw.statusCode))
			if rw.statusCode >= 500 {
				span.SetStatus(codes.Error, http.StatusText(rw.statusCode))
			}
		})
	}
}

func Measure() Middleware {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			start := time.Now()

			rw := &responseWriter{
				ResponseWriter: w,
				statusCode:     http.StatusOK,
			}

			next.ServeHTTP(rw, r)

			latency := time.Since(start).Milliseconds()

			attribs := attribute.NewSet(
				attribute.String("route", r.URL.Path),
				attribute.String("method", r.Method),
				attribute.Int("status_code", rw.statusCode),
			)

			telemetry.RequestsLatency.Record(r.Context(),
				latency,
				metric.WithAttributeSet(attribs))

			telemetry.RequestsCounter.Add(r.Context(), 1, metric.WithAttributeSet(attribs))
		})
	}
}

func Recover(env config.Env) Middleware {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			defer func() {
				if rec := recover(); rec != nil {
					logger := logging.Get(r.Context())

					err := fmt.Errorf("%+v", rec)
					if env == config.EnvProduction {
						logger.Error("recovered from panic", "error", err)
					} else {
						stackTrace := string(debug.Stack())
						logger.Error("recovered from panic", "error", err, "stack-trace", stackTrace)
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

type responseWriter struct {
	http.ResponseWriter
	statusCode int
}

func (rw *responseWriter) WriteHeader(code int) {
	rw.statusCode = code
	rw.ResponseWriter.WriteHeader(code)
}

func Logging() Middleware {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			start := time.Now()

			rw := &responseWriter{
				ResponseWriter: w,
				statusCode:     http.StatusOK,
			}

			next.ServeHTTP(rw, r)

			latency := fmt.Sprintf("%dms", time.Since(start).Milliseconds())
			logger := logging.Get(r.Context())
			logger.Info(
				"HTTP Request Processed",
				"method", r.Method,
				"path", r.URL.Path,
				"status-code", rw.statusCode,
				"status", http.StatusText(rw.statusCode),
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
