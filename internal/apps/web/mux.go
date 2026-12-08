package web

import (
	"bytes"
	"encoding/json"
	"fmt"
	"net/http"
	"slices"

	"github.com/AdventurerAmer/shortner/telemetry"
)

type Middleware func(next http.Handler) http.Handler

type Handler func(w http.ResponseWriter, r *http.Request) error

func (f Handler) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	if err := f(w, r); err != nil {
		traceId := telemetry.GetTraceId(r.Context()).String()
		resp := newErrorResponse(err, traceId)
		WriteJSON(resp, errToStatus(err), w)
	}
}

func Chain(h http.Handler, mw ...Middleware) http.Handler {
	for _, m := range slices.Backward(mw) {
		h = m(h)
	}
	return h
}

func WriteJSON(resp any, status int, w http.ResponseWriter) error {
	payload, err := json.Marshal(resp)
	if err != nil {
		return fmt.Errorf("marshaling payload to json failed: %w", err)
	}

	w.Header().Add("Content-Type", "application/json")
	w.WriteHeader(status)

	b := &bytes.Buffer{}
	if _, err := b.Write(payload); err != nil {
		return fmt.Errorf("writing marshaled payload to a buffer failed: %w", err)
	}

	if _, err = w.Write(b.Bytes()); err != nil {
		return fmt.Errorf("writing response failed: %w", err)
	}

	return nil
}
