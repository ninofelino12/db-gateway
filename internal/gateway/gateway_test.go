package gateway

import (
	"context"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"db-gateway/internal/config"
)

func newTestGateway(t *testing.T, mutate func(*config.Config)) (*Gateway, *http.ServeMux) {
	t.Helper()
	cfg := config.Config{
		Port:           "8080",
		RequestTimeout: 5 * time.Second,
		MaxBodyBytes:   1 << 20,
		AuthMode:       config.AuthModeOff,
	}
	if mutate != nil {
		mutate(&cfg)
	}
	logger := slog.New(slog.NewJSONHandler(io.Discard, nil))
	gw, err := New(context.Background(), cfg, logger)
	if err != nil {
		t.Fatalf("gateway.New: %v", err)
	}
	t.Cleanup(func() { _ = gw.Close() })

	mux := http.NewServeMux()
	gw.RegisterRoutes(mux)
	return gw, mux
}

func TestHealthAndReadyDisabledBackends(t *testing.T) {
	_, mux := newTestGateway(t, nil)

	req := httptest.NewRequest(http.MethodGet, "/health", nil)
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200 on /health, got %d", rec.Code)
	}

	var body map[string]any
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
		t.Fatalf("decode /health: %v", err)
	}
	if ok, _ := body["ok"].(bool); !ok {
		t.Fatalf("expected ok=true, got %v", body)
	}

	readyReq := httptest.NewRequest(http.MethodGet, "/ready", nil)
	readyRec := httptest.NewRecorder()
	mux.ServeHTTP(readyRec, readyReq)
	if readyRec.Code != http.StatusOK {
		t.Fatalf("expected 200 on /ready, got %d", readyRec.Code)
	}
}

func TestDisabledBackendErrors(t *testing.T) {
	_, mux := newTestGateway(t, nil)

	endpoints := []struct {
		method string
		path   string
		body   string
	}{
		{http.MethodGet, "/api/v1/rtdb/devices", ""},
		{http.MethodGet, "/api/v1/firestore/collections", ""},
		{http.MethodGet, "/api/v1/firestore/items", ""},
		{http.MethodGet, "/api/v1/neon/tables", ""},
		{http.MethodPost, "/api/v1/neon/query", `{"sql":"SELECT 1"}`},
	}

	for _, ep := range endpoints {
		req := httptest.NewRequest(ep.method, ep.path, strings.NewReader(ep.body))
		rec := httptest.NewRecorder()
		mux.ServeHTTP(rec, req)
		if rec.Code != http.StatusServiceUnavailable {
			t.Fatalf("%s %s expected 503 when disabled, got %d (%s)", ep.method, ep.path, rec.Code, rec.Body.String())
		}
	}
}

func TestCleanRTDBPath(t *testing.T) {
	valid, err := cleanRTDBPath("/devices/esp32-01/")
	if err != nil || valid != "devices/esp32-01" {
		t.Fatalf("expected devices/esp32-01, got %q (err=%v)", valid, err)
	}

	badPaths := []string{
		"../secret",
		"devices/bad.key",
		"devices/bad#key",
		"devices/$key",
	}
	for _, p := range badPaths {
		if _, err := cleanRTDBPath(p); err == nil {
			t.Fatalf("expected error for invalid RTDB path %q", p)
		}
	}
}

func TestParseQualifiedTableAndValidateIdent(t *testing.T) {
	id, err := parseQualifiedTable("devices")
	if err != nil || id.Sanitize() != `"public"."devices"` {
		t.Fatalf("unexpected sanitized table: %v, err=%v", id, err)
	}

	id2, err := parseQualifiedTable("iot.telemetry_logs")
	if err != nil || id2.Sanitize() != `"iot"."telemetry_logs"` {
		t.Fatalf("unexpected sanitized table: %v, err=%v", id2, err)
	}

	for _, bad := range []string{"", "users; DROP TABLE users;--", "a.b.c", "123bad"} {
		if _, err := parseQualifiedTable(bad); err == nil {
			t.Fatalf("expected error for invalid table %q", bad)
		}
	}

	col, err := validateIdent("created_at")
	if err != nil || col != `"created_at"` {
		t.Fatalf("unexpected col: %q, err=%v", col, err)
	}
	if _, err := validateIdent("name; --"); err == nil {
		t.Fatalf("expected error for SQL injection identifier")
	}
}

func TestResourceAllowlists(t *testing.T) {
	_, mux := newTestGateway(t, func(c *config.Config) {
		c.RTDBAllowedPrefixes = []string{"devices", "telemetry/esp32"}
		c.FirestoreAllowedCollections = []string{"items", "device"}
		c.NeonAllowedTables = []string{"devices", "iot.logs"}
	})

	tests := []struct {
		method     string
		path       string
		wantStatus int
	}{
		// Diizinkan oleh allowlist -> lanjut ke check backend (503 karena backend disabled di test)
		{http.MethodGet, "/api/v1/rtdb/devices/esp-1", http.StatusServiceUnavailable},
		{http.MethodGet, "/api/v1/rtdb/telemetry/esp32/temp", http.StatusServiceUnavailable},
		{http.MethodGet, "/api/v1/firestore/items", http.StatusServiceUnavailable},
		{http.MethodGet, "/api/v1/neon/tables/devices", http.StatusServiceUnavailable},
		{http.MethodGet, "/api/v1/neon/tables/iot.logs", http.StatusServiceUnavailable},

		// Ditolak oleh allowlist -> 403 Forbidden
		{http.MethodGet, "/api/v1/rtdb", http.StatusForbidden},
		{http.MethodGet, "/api/v1/rtdb/secrets/key", http.StatusForbidden},
		{http.MethodGet, "/api/v1/firestore/users", http.StatusForbidden},
		{http.MethodGet, "/api/v1/neon/tables/admin_users", http.StatusForbidden},
		{http.MethodGet, "/api/v1/neon/tables/private.devices", http.StatusForbidden},
	}

	for _, tc := range tests {
		req := httptest.NewRequest(tc.method, tc.path, nil)
		rec := httptest.NewRecorder()
		mux.ServeHTTP(rec, req)
		if rec.Code != tc.wantStatus {
			t.Fatalf("%s %s expected %d, got %d (%s)", tc.method, tc.path, tc.wantStatus, rec.Code, rec.Body.String())
		}
	}
}

func TestHomePage(t *testing.T) {
	_, mux := newTestGateway(t, nil)

	req := httptest.NewRequest(http.MethodGet, "/", nil)
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200 on GET /, got %d", rec.Code)
	}
	ct := rec.Header().Get("Content-Type")
	if !strings.Contains(ct, "text/html") {
		t.Fatalf("expected text/html content type, got %q", ct)
	}
	if !strings.Contains(rec.Body.String(), "Database Terhubung") {
		t.Fatalf("expected home page HTML content")
	}
}

func TestEnvTestSyntaxAndMasking(t *testing.T) {
	_, mux := newTestGateway(t, nil)

	envBody := `
PORT=9090
AUTH_MODE=api_key
GATEWAY_API_KEYS=super-secret-token-1234
NEON_DATABASE_URL=postgres://admin:verysecretpass@ep-demo.aws.neon.tech/appdb?sslmode=require
FIREBASE_DATABASE_URL=https://demo-rtdb.firebaseio.com
UNKNOWN_CUSTOM_VAR=hello
bad_line_without_equals
`
	payload, _ := json.Marshal(map[string]any{
		"env_text":         envBody,
		"test_connections": false,
	})

	req := httptest.NewRequest(http.MethodPost, "/api/v1/env/test", strings.NewReader(string(payload)))
	req.Header.Set("Content-Type", "application/json")
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200 on /api/v1/env/test, got %d (%s)", rec.Code, rec.Body.String())
	}

	rawResp := rec.Body.String()
	if strings.Contains(rawResp, "verysecretpass") {
		t.Fatalf("NEON password leaked in response: %s", rawResp)
	}
	if strings.Contains(rawResp, "super-secret-token-1234") {
		t.Fatalf("API key leaked in response: %s", rawResp)
	}
	if !strings.Contains(rawResp, "ep-demo.aws.neon.tech/appdb") {
		t.Fatalf("expected sanitized Neon host/db in response: %s", rawResp)
	}

	var parsed struct {
		OK   bool `json:"ok"`
		Data struct {
			ValidConfig  bool     `json:"valid_config"`
			InvalidLines []int    `json:"invalid_lines"`
			UnknownKeys  []string `json:"unknown_keys"`
			Tested       bool     `json:"tested"`
		} `json:"data"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &parsed); err != nil {
		t.Fatalf("decode response: %v", err)
	}
	if !parsed.OK {
		t.Fatalf("expected ok=true")
	}
	if parsed.Data.ValidConfig {
		t.Fatalf("expected valid_config=false because of bad_line_without_equals")
	}
	if len(parsed.Data.InvalidLines) != 1 {
		t.Fatalf("expected 1 invalid line, got %v", parsed.Data.InvalidLines)
	}
	if len(parsed.Data.UnknownKeys) != 1 || parsed.Data.UnknownKeys[0] != "UNKNOWN_CUSTOM_VAR" {
		t.Fatalf("expected UNKNOWN_CUSTOM_VAR in unknown_keys, got %v", parsed.Data.UnknownKeys)
	}
}
