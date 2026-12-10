package web

import (
	"context"
	"log/slog"
	"net"
	"net/http"
	"slices"
	"time"

	"github.com/AdventurerAmer/shortner/logging"
)

type Check func(ctx context.Context) error

type Server struct {
	logger      *logging.Logger
	mux         *http.ServeMux
	checks      map[string]Check
	middlewares []Middleware
}

func New(logger *logging.Logger) *Server {
	s := &Server{
		logger: logger,
		mux:    http.NewServeMux(),
		checks: make(map[string]Check),
	}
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

	ch := make(chan error)

	go func() {
		ch <- srv.Serve(ln)
	}()

	select {
	case err := <-ch:
		return err
	case <-ctx.Done():
	}

	s.logger.Info("shutting down", "grace", grace)

	sctx, cancel := context.WithTimeout(context.Background(), grace)
	defer cancel()

	if err := srv.Shutdown(sctx); err != nil {
		return err
	}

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
