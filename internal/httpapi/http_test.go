package httpapi_test

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/11DingKing/yangquan-summer-care/internal/clock"
	"github.com/11DingKing/yangquan-summer-care/internal/domain/identity"
	"github.com/11DingKing/yangquan-summer-care/internal/httpapi"
	"github.com/11DingKing/yangquan-summer-care/internal/service"
	store "github.com/11DingKing/yangquan-summer-care/internal/storage/sqlite"
)

type httpFixture struct {
	handler http.Handler
	db      *store.DB
	now     time.Time
}

func newHTTPFixture(t *testing.T) httpFixture {
	t.Helper()
	ctx := context.Background()
	database, err := store.Open(ctx, filepath.Join(t.TempDir(), "http.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = database.Close() })
	now := time.Date(2026, 8, 22, 6, 0, 0, 0, time.UTC)
	if err := database.SeedTenant(ctx, "tenant_south", "South Coast", "Asia/Shanghai", now); err != nil {
		t.Fatal(err)
	}
	user, err := identity.NewUser("usr_commander", "tenant_south", "commander", "Commander", "long-password", identity.RoleCommander, now)
	if err != nil {
		t.Fatal(err)
	}
	if err := database.Users().Create(ctx, user); err != nil {
		t.Fatal(err)
	}
	application, err := service.New(database, clock.NewManual(now), 8*time.Hour)
	if err != nil {
		t.Fatal(err)
	}
	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	server := httpapi.New(":0", application, database, logger)
	return httpFixture{handler: server.Handler(), db: database, now: now}
}

func requestJSON(t *testing.T, handler http.Handler, method, path, token string, body any, headers map[string]string) *httptest.ResponseRecorder {
	t.Helper()
	var reader io.Reader
	if body != nil {
		encoded, err := json.Marshal(body)
		if err != nil {
			t.Fatal(err)
		}
		reader = bytes.NewReader(encoded)
	}
	request := httptest.NewRequest(method, path, reader)
	if body != nil {
		request.Header.Set("Content-Type", "application/json")
	}
	if token != "" {
		request.Header.Set("Authorization", "Bearer "+token)
	}
	for name, value := range headers {
		request.Header.Set(name, value)
	}
	response := httptest.NewRecorder()
	handler.ServeHTTP(response, request)
	return response
}

func decodeResponse[T any](t *testing.T, response *httptest.ResponseRecorder) T {
	t.Helper()
	var value T
	if err := json.Unmarshal(response.Body.Bytes(), &value); err != nil {
		t.Fatalf("decode %q: %v", response.Body.String(), err)
	}
	return value
}

func login(t *testing.T, fx httpFixture) string {
	t.Helper()
	response := requestJSON(t, fx.handler, http.MethodPost, "/v1/sessions/login", "", map[string]any{"tenant_id": "tenant_south", "username": "commander", "password": "long-password"}, nil)
	if response.Code != http.StatusOK {
		t.Fatalf("login status=%d body=%s", response.Code, response.Body.String())
	}
	var body struct {
		Token     string    `json:"token"`
		ExpiresAt time.Time `json:"expires_at"`
	}
	body = decodeResponse[struct {
		Token     string    `json:"token"`
		ExpiresAt time.Time `json:"expires_at"`
	}](t, response)
	if body.Token == "" || !body.ExpiresAt.Equal(fx.now.Add(8*time.Hour)) {
		t.Fatalf("login body = %#v", body)
	}
	return body.Token
}

func TestHealthAndReadinessArePublic(t *testing.T) {
	fx := newHTTPFixture(t)
	for _, path := range []string{"/healthz", "/readyz"} {
		response := requestJSON(t, fx.handler, http.MethodGet, path, "", nil, map[string]string{"X-Request-ID": "probe-123"})
		if response.Code != http.StatusOK {
			t.Fatalf("%s status=%d body=%s", path, response.Code, response.Body.String())
		}
		if response.Header().Get("X-Request-ID") != "probe-123" {
			t.Fatalf("%s request id missing", path)
		}
		var body map[string]string
		body = decodeResponse[map[string]string](t, response)
		if body["status"] == "" {
			t.Fatalf("%s body=%#v", path, body)
		}
	}
}

func TestLoginRejectsBadCredentialsWithoutLeakingCause(t *testing.T) {
	fx := newHTTPFixture(t)
	for _, body := range []map[string]any{
		{"tenant_id": "tenant_south", "username": "commander", "password": "wrong-password"},
		{"tenant_id": "tenant_south", "username": "missing", "password": "wrong-password"},
	} {
		response := requestJSON(t, fx.handler, http.MethodPost, "/v1/sessions/login", "", body, map[string]string{"X-Request-ID": "login-failed"})
		if response.Code != http.StatusUnauthorized {
			t.Fatalf("status=%d body=%s", response.Code, response.Body.String())
		}
		if strings.Contains(strings.ToLower(response.Body.String()), "password") || strings.Contains(strings.ToLower(response.Body.String()), "not found") {
			t.Fatalf("credential cause leaked: %s", response.Body.String())
		}
		var result struct {
			Error struct {
				Code      string `json:"code"`
				RequestID string `json:"request_id"`
			} `json:"error"`
		}
		result = decodeResponse[struct {
			Error struct {
				Code      string `json:"code"`
				RequestID string `json:"request_id"`
			} `json:"error"`
		}](t, response)
		if result.Error.Code != "unauthorized" || result.Error.RequestID != "login-failed" {
			t.Fatalf("error contract = %#v", result)
		}
	}
}

func TestAuthenticatedPlanWorkflowAndPagination(t *testing.T) {
	fx := newHTTPFixture(t)
	token := login(t, fx)
	create := requestJSON(t, fx.handler, http.MethodPost, "/v1/plans", token, map[string]any{
		"name": "Zitan coastal response", "storm_name": "Zitan", "level": "IV",
		"starts_at": fx.now, "ends_at": fx.now.Add(72 * time.Hour),
	}, map[string]string{"X-Request-ID": "create-plan-1"})
	if create.Code != http.StatusCreated {
		t.Fatalf("create status=%d body=%s", create.Code, create.Body.String())
	}
	var plan struct {
		ID      string `json:"id"`
		Status  string `json:"status"`
		Version int64  `json:"version"`
	}
	plan = decodeResponse[struct {
		ID      string `json:"id"`
		Status  string `json:"status"`
		Version int64  `json:"version"`
	}](t, create)
	if plan.ID == "" || plan.Status != "draft" || plan.Version != 1 {
		t.Fatalf("created plan = %#v", plan)
	}
	activate := requestJSON(t, fx.handler, http.MethodPost, "/v1/plans/"+plan.ID+"/activate", token, map[string]any{"version": plan.Version}, nil)
	if activate.Code != http.StatusOK {
		t.Fatalf("activate status=%d body=%s", activate.Code, activate.Body.String())
	}
	list := requestJSON(t, fx.handler, http.MethodGet, "/v1/plans?status=active&limit=10", token, nil, nil)
	if list.Code != http.StatusOK {
		t.Fatalf("list status=%d body=%s", list.Code, list.Body.String())
	}
	var page struct {
		Items []struct {
			ID     string `json:"id"`
			Status string `json:"status"`
		} `json:"items"`
		Total int `json:"total"`
	}
	page = decodeResponse[struct {
		Items []struct {
			ID     string `json:"id"`
			Status string `json:"status"`
		} `json:"items"`
		Total int `json:"total"`
	}](t, list)
	if page.Total != 1 || len(page.Items) != 1 || page.Items[0].ID != plan.ID || page.Items[0].Status != "active" {
		t.Fatalf("page = %#v", page)
	}
}

func TestAuthenticationAndJSONContracts(t *testing.T) {
	fx := newHTTPFixture(t)
	missing := requestJSON(t, fx.handler, http.MethodGet, "/v1/plans", "", nil, nil)
	if missing.Code != http.StatusUnauthorized {
		t.Fatalf("missing token status=%d", missing.Code)
	}
	token := login(t, fx)
	unknown := requestJSON(t, fx.handler, http.MethodPost, "/v1/plans", token, map[string]any{"name": "Plan", "unknown": true}, nil)
	if unknown.Code != http.StatusBadRequest {
		t.Fatalf("unknown field status=%d body=%s", unknown.Code, unknown.Body.String())
	}
	badLimit := requestJSON(t, fx.handler, http.MethodGet, "/v1/plans?limit=999", token, nil, nil)
	if badLimit.Code != http.StatusBadRequest {
		t.Fatalf("bad limit status=%d body=%s", badLimit.Code, badLimit.Body.String())
	}
}

func TestLogoutRevokesTokenForSubsequentRequests(t *testing.T) {
	fx := newHTTPFixture(t)
	token := login(t, fx)
	logout := requestJSON(t, fx.handler, http.MethodPost, "/v1/sessions/logout", token, nil, nil)
	if logout.Code != http.StatusNoContent {
		t.Fatalf("logout status=%d body=%s", logout.Code, logout.Body.String())
	}
	after := requestJSON(t, fx.handler, http.MethodGet, "/v1/plans", token, nil, nil)
	if after.Code != http.StatusUnauthorized {
		t.Fatalf("revoked token status=%d body=%s", after.Code, after.Body.String())
	}
}
