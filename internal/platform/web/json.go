package web

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"

	"github.com/AdventurerAmer/shortner/internal/platform/telemetry"
)

func ReadJSON(r *http.Request, v any) error {
	contentType := r.Header.Get("Content-Type")
	if contentType != "application/json" {
		return newUnsupportedContentType(contentType)
	}

	dec := json.NewDecoder(r.Body)
	dec.DisallowUnknownFields()
	if err := dec.Decode(v); err != nil {
		var (
			synatxErr        *json.SyntaxError
			unmarshalTypeErr *json.UnmarshalTypeError
			maxBytesErr      *http.MaxBytesError
		)
		switch {
		case errors.Is(err, io.ErrUnexpectedEOF):
			return newBadRequest("body contains malformed JSON")
		case errors.Is(err, io.EOF):
			return newBadRequest("body is empty")
		case errors.As(err, &synatxErr):
			msg := fmt.Sprintf("body contains malformed JSON at character %d", synatxErr.Offset)
			return newBadRequest(msg)
		case errors.As(err, &maxBytesErr):
			return newBadRequest("body is too large")
		case errors.As(err, &unmarshalTypeErr):
			if unmarshalTypeErr.Field != "" {
				msg := fmt.Sprintf("body contains incorrect JSON type for field %q", unmarshalTypeErr.Field)
				return newBadRequest(msg)
			} else {
				msg := fmt.Sprintf("body contains malformed JSON at character %d", unmarshalTypeErr.Offset)
				return newBadRequest(msg)
			}
		}
		return fmt.Errorf("decode json: %w", err)
	}

	if dec.More() {
		return newBadRequest("request body must contain only one JSON object")
	}

	return nil
}

func WriteJSON(resp any, status int, w http.ResponseWriter) {
	w.Header().Add("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(resp)
}

func WriteError(err error, w http.ResponseWriter, r *http.Request) {
	status := errToStatus(err)
	resp := newErrorResponse(err, telemetry.GetTraceId(r.Context()).String())
	if status >= 500 {
		slog.ErrorContext(r.Context(), "internal server error", "error", err)
	}
	WriteJSON(resp, status, w)
}
