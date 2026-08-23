package httpapi

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"strings"

	"github.com/11DingKing/yangquan-summer-care/internal/domain/common"
	"github.com/11DingKing/yangquan-summer-care/internal/service"
)

type errorBody struct {
	Error apiError `json:"error"`
}

type apiError struct {
	Code       string                  `json:"code"`
	Message    string                  `json:"message"`
	RequestID  string                  `json:"request_id"`
	Violations []common.FieldViolation `json:"violations,omitempty"`
}

func decodeJSON(request *http.Request, target any) error {
	if request.Body == nil {
		return common.ErrInvalid
	}
	decoder := json.NewDecoder(io.LimitReader(request.Body, 1<<20))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(target); err != nil {
		return common.ErrInvalid
	}
	var extra any
	if err := decoder.Decode(&extra); !errors.Is(err, io.EOF) {
		return common.ErrInvalid
	}
	return nil
}

func writeJSON(response http.ResponseWriter, status int, value any) {
	response.Header().Set("Content-Type", "application/json; charset=utf-8")
	response.WriteHeader(status)
	_ = json.NewEncoder(response).Encode(value)
}

func writeError(response http.ResponseWriter, request *http.Request, err error) {
	status, code := statusFor(err)
	message := "request could not be completed"
	if status < 500 {
		message = publicMessage(code)
	}
	requestID := RequestID(request.Context())
	body := errorBody{Error: apiError{Code: code, Message: message, RequestID: requestID}}
	var validation *common.ValidationError
	if errors.As(err, &validation) {
		body.Error.Violations = append([]common.FieldViolation(nil), validation.Violations...)
	}
	writeJSON(response, status, body)
}

func statusFor(err error) (int, string) {
	switch {
	case errors.Is(err, common.ErrUnauthorized):
		return http.StatusUnauthorized, "unauthorized"
	case errors.Is(err, common.ErrForbidden):
		return http.StatusForbidden, "forbidden"
	case errors.Is(err, common.ErrNotFound):
		return http.StatusNotFound, "not_found"
	case errors.Is(err, common.ErrAlreadyExists):
		return http.StatusConflict, "already_exists"
	case errors.Is(err, common.ErrVersion):
		return http.StatusConflict, "version_conflict"
	case errors.Is(err, common.ErrCapacity):
		return http.StatusConflict, "capacity_exceeded"
	case errors.Is(err, common.ErrConflict):
		return http.StatusConflict, "conflict"
	case errors.Is(err, common.ErrTransition):
		return http.StatusUnprocessableEntity, "invalid_transition"
	case errors.Is(err, common.ErrInvalid):
		return http.StatusBadRequest, "invalid_request"
	case errors.Is(err, context.Canceled):
		return 499, "request_cancelled"
	case errors.Is(err, context.DeadlineExceeded):
		return http.StatusGatewayTimeout, "deadline_exceeded"
	default:
		return http.StatusInternalServerError, "internal_error"
	}
}

func publicMessage(code string) string {
	switch code {
	case "unauthorized":
		return "authentication is required or has expired"
	case "forbidden":
		return "the current role cannot perform this operation"
	case "not_found":
		return "the requested resource was not found"
	case "already_exists":
		return "an equivalent resource already exists"
	case "version_conflict":
		return "the resource changed; refresh and retry"
	case "capacity_exceeded":
		return "the requested capacity is unavailable"
	case "conflict":
		return "the operation conflicts with current state"
	case "invalid_transition":
		return "the resource cannot enter that state"
	case "deadline_exceeded":
		return "the operation exceeded its deadline"
	case "request_cancelled":
		return "the request was cancelled"
	default:
		return "the request is invalid"
	}
}

func bearerToken(request *http.Request) string {
	header := strings.TrimSpace(request.Header.Get("Authorization"))
	parts := strings.SplitN(header, " ", 2)
	if len(parts) != 2 || !strings.EqualFold(parts[0], "Bearer") {
		return ""
	}
	return strings.TrimSpace(parts[1])
}

func actorFrom(request *http.Request) (service.Actor, error) {
	actor, ok := request.Context().Value(actorKey{}).(service.Actor)
	if !ok {
		return service.Actor{}, common.ErrUnauthorized
	}
	return actor, nil
}
