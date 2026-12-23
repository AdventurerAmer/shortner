package web

import (
	"context"
	"errors"
	"log/slog"
	"net"
	"net/http"
	"slices"
	"sync"
	"time"

	"github.com/AdventurerAmer/shortner/logging"
	"github.com/prometheus/client_golang/prometheus/promhttp"
)

type Check func(ctx context.Context) error

type Server struct {
	logger      *logging.Logger
	mux         *http.ServeMux
	checks      map[string]Check
	middlewares []Middleware
	tasks       []task
}

type taskFunc func(context.Context) error

type task struct {
	name string
	run  taskFunc
}

func New(logger *logging.Logger) *Server {
	s := &Server{
		logger: logger,
		mux:    http.NewServeMux(),
		checks: make(map[string]Check),
	}
	s.mux.Handle("GET /metrics", promhttp.Handler())
	s.mux.HandleFunc("GET /healthz", s.healthz)
	s.mux.HandleFunc("GET /readyz", s.readyz)
	return s
}

func (s *Server) AddCheck(name string, check Check) {
	s.checks[name] = check
}

func (s *Server) Use(mw Middleware) {
	s.middlewares = append(s.middlewares, mw)
}

func (s *Server) Handle(pattern string, handler Handler, mw ...Middleware) {
	var h http.Handler = handler

	for _, m := range slices.Backward(mw) {
		h = m(h)
	}

	for _, m := range slices.Backward(s.middlewares) {
		h = m(h)
	}

	s.mux.Handle(pattern, h)
}

func (s *Server) Go(name string, run taskFunc) {
	s.tasks = append(s.tasks, task{name: name, run: run})
}

func (s *Server) Run(ctx context.Context, addr string, grace time.Duration) error {
	protocols := &http.Protocols{}
	protocols.SetHTTP1(true)
	protocols.SetUnencryptedHTTP2(true)

	srv := &http.Server{
		Handler:           s.mux,
		Protocols:         protocols,
		ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout:       10 * time.Second,
		WriteTimeout:      30 * time.Second,
		IdleTimeout:       2 * time.Minute,
		ErrorLog:          slog.NewLogLogger(s.logger.Handler(), slog.LevelWarn),
	}

	ln, err := net.Listen("tcp", addr)
	if err != nil {
		return err
	}
	s.logger.Info("listening", "addr", ln.Addr().String())

	errCh := make(chan error, len(s.tasks)+1)

	go func() {
		errCh <- srv.Serve(ln)
	}()

	ctx, cancel := context.WithCancel(ctx)
	defer cancel()

	var wg sync.WaitGroup
	for _, t := range s.tasks {
		wg.Go(func() {
			if err := t.run(ctx); err != nil {
				errCh <- err
			}
		})
	}

	var failed error
	select {
	case failed = <-errCh:
		cancel()
	case <-ctx.Done():
	}

	s.logger.Info("shutting down", "grace", grace)

	sctx, cancel := context.WithTimeout(context.Background(), grace)
	defer cancel()

	if err := srv.Shutdown(sctx); err != nil {
		return errors.Join(failed, err)
	}

	wg.Wait()

	s.logger.Info("stopped")
	return nil
}

func (s *Server) healthz(w http.ResponseWriter, r *http.Request) {
	WriteJSON(map[string]string{"status": "ok"}, http.StatusOK, w)
}

func (s *Server) readyz(w http.ResponseWriter, r *http.Request) {
	ctx, cancel := context.WithTimeout(r.Context(), 2*time.Second)
	defer cancel()

	status := http.StatusOK
	resp := make(map[string]string, len(s.checks))

	for name, check := range s.checks {
		resp[name] = "ok"
		if err := check(ctx); err != nil {
			resp[name] = "down"
			status = http.StatusServiceUnavailable
			s.logger.WarnContext(ctx, "not ready", "check", name, "error", err)
		}
	}

	WriteJSON(resp, status, w)
}
