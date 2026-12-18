package web

import (
	"errors"
	"fmt"
	"net/http"

	"github.com/AdventurerAmer/shortner/errs"
)

type unsupportedContentType struct {
	ContentType string
}

func (u unsupportedContentType) Error() string {
	return fmt.Sprintf("unsupported content type: %s", u.ContentType)
}

func newUnsupportedContentType(contentType string) unsupportedContentType {
	return unsupportedContentType{ContentType: contentType}
}

type badRequest struct {
	Message string
}

func newBadRequest(msg string) badRequest {
	return badRequest{Message: msg}
}

func (b badRequest) Error() string {
	return b.Message
}

type errorResponse struct {
	TraceId string             `json:"traceId"`
	Code    string             `json:"code"`
	Message string             `json:"message"`
	Fields  *map[string]string `json:"fields,omitempty"`
}

func newErrorResponse(err error, traceId string) errorResponse {
	code := errToCode(err)
	msg := err.Error()

	if code == "internal" {
		msg = "internal server error"
	}

	resp := errorResponse{
		TraceId: traceId,
		Code:    code,
		Message: msg,
	}

	var v *errs.Validation
	if errors.As(err, &v) {
		resp.Fields = &v.Fields
	}

	return resp
}

func errToStatus(err error) int {
	var (
		validation *errs.Validation
	)
	switch {
	case errors.As(err, &validation),
		errors.Is(err, errs.FailedPrecondition):
		return http.StatusUnprocessableEntity
	case errors.Is(err, errs.NotFound):
		return http.StatusNotFound
	case errors.Is(err, errs.AlreadyExists):
		return http.StatusConflict
	case errors.Is(err, errs.Unauthenticated), errors.Is(err, errs.Unverified):
		return http.StatusUnauthorized
	case errors.As(err, &unsupportedContentType{}):
		return http.StatusUnsupportedMediaType
	case errors.As(err, &badRequest{}):
		return http.StatusBadRequest
	default:
		return http.StatusInternalServerError
	}
}

func errToCode(err error) string {
	var (
		validation *errs.Validation
	)
	switch {
	case errors.As(err, &validation):
		return "validation"
	case errors.Is(err, errs.FailedPrecondition):
		return "failed_precondition"
	case errors.Is(err, errs.Unverified):
		return "unverified"
	case errors.Is(err, errs.NotFound):
		return "not_found"
	case errors.Is(err, errs.AlreadyExists):
		return "already_exists"
	case errors.As(err, &unsupportedContentType{}):
		return "unsupported_content_type"
	case errors.As(err, &badRequest{}):
		return "bad_request"
	default:
		return "internal"
	}
}
