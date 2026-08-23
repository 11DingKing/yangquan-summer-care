package httpapi

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"log/slog"
	"net/http"
	"runtime/debug"
	"strings"
	"time"

	"github.com/11DingKing/yangquan-summer-care/internal/service"
)

type requestIDKey struct{}
type actorKey struct{}

func RequestID(ctx context.Context) string {
	value, _ := ctx.Value(requestIDKey{}).(string)
	return value
}

func middleware(logger *slog.Logger, application *service.Service, next http.Handler) http.Handler {
	return requestID(recoverPanic(logger, accessLog(logger, authenticate(application, next))))
}

func requestID(next http.Handler) http.Handler {
	return http.HandlerFunc(func(response http.ResponseWriter, request *http.Request) {
		value := strings.TrimSpace(request.Header.Get("X-Request-ID"))
		if value == "" || len(value) > 128 {
			bytes := make([]byte, 12)
			if _, err := rand.Read(bytes); err == nil {
				value = hex.EncodeToString(bytes)
			} else {
				value = time.Now().UTC().Format("20060102150405.000000000")
			}
		}
		response.Header().Set("X-Request-ID", value)
		ctx := context.WithValue(request.Context(), requestIDKey{}, value)
		next.ServeHTTP(response, request.WithContext(ctx))
	})
}

func authenticate(application *service.Service, next http.Handler) http.Handler {
	return http.HandlerFunc(func(response http.ResponseWriter, request *http.Request) {
		if request.URL.Path == "/healthz" || request.URL.Path == "/readyz" || request.URL.Path == "/v1/sessions/login" {
			next.ServeHTTP(response, request)
			return
		}
		actor, err := application.Authenticate(request.Context(), bearerToken(request), RequestID(request.Context()))
		if err != nil {
			writeError(response, request, err)
			return
		}
		ctx := context.WithValue(request.Context(), actorKey{}, actor)
		next.ServeHTTP(response, request.WithContext(ctx))
	})
}

type responseRecorder struct {
	http.ResponseWriter
	status int
	bytes  int
}

func (r *responseRecorder) WriteHeader(status int) {
	if r.status != 0 {
		return
	}
	r.status = status
	r.ResponseWriter.WriteHeader(status)
}

func (r *responseRecorder) Write(value []byte) (int, error) {
	if r.status == 0 {
		r.WriteHeader(http.StatusOK)
	}
	count, err := r.ResponseWriter.Write(value)
	r.bytes += count
	return count, err
}

func accessLog(logger *slog.Logger, next http.Handler) http.Handler {
	return http.HandlerFunc(func(response http.ResponseWriter, request *http.Request) {
		started := time.Now()
		recorder := &responseRecorder{ResponseWriter: response}
		next.ServeHTTP(recorder, request)
		status := recorder.status
		if status == 0 {
			status = http.StatusOK
		}
		logger.InfoContext(request.Context(), "http request",
			"method", request.Method, "path", request.URL.Path, "status", status,
			"bytes", recorder.bytes, "duration", time.Since(started), "request_id", RequestID(request.Context()))
	})
}

func recoverPanic(logger *slog.Logger, next http.Handler) http.Handler {
	return http.HandlerFunc(func(response http.ResponseWriter, request *http.Request) {
		defer func() {
			if value := recover(); value != nil {
				logger.ErrorContext(request.Context(), "panic recovered", "panic", value, "stack", string(debug.Stack()), "request_id", RequestID(request.Context()))
				writeError(response, request, errors.New("panic recovered"))
			}
		}()
		next.ServeHTTP(response, request)
	})
}
