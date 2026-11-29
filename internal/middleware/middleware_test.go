package middleware_test

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"db-gateway/internal/config"
	"db-gateway/internal/middleware"
	"db-gateway/internal/response"
)

type stubVerifier struct {
	fn func(ctx context.Context, token string) (middleware.AuthPrincipal, error)
}

func (s stubVerifier) VerifyIDToken(ctx context.Context, token string) (middleware.AuthPrincipal, error) {
	return s.fn(ctx, token)
}

func discardLogger() *slog.Logger {
	return slog.New(slog.NewJSONHandler(io.Discard, nil))
}

func TestRequestIDAndRecovery(t *testing.T) {
	h := middleware.Chain(
		http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if r.URL.Path == "/panic" {
				panic("boom")
			}
			response.JSON(w, http.StatusOK, middleware.GetRequestID(r.Context()), map[string]string{"ok": "yes"})
		}),
		middleware.RequestID(),
		middleware.Recovery(discardLogger()),
	)

	req := httptest.NewRequest(http.MethodGet, "/ok", nil)
	req.Header.Set("X-Request-ID", "trace-123")
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d", rec.Code)
	}
	if rec.Header().Get("X-Request-ID") != "trace-123" {
		t.Fatalf("expected X-Request-ID trace-123, got %q", rec.Header().Get("X-Request-ID"))
	}

	panicReq := httptest.NewRequest(http.MethodGet, "/panic", nil)
	panicRec := httptest.NewRecorder()
	h.ServeHTTP(panicRec, panicReq)

	if panicRec.Code != http.StatusInternalServerError {
		t.Fatalf("expected 500 on panic, got %d", panicRec.Code)
	}
}

func TestCORS(t *testing.T) {
	h := middleware.CORS([]string{"https://app.example.com"}, "GET,POST", "Content-Type,X-API-Key")(
		http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.WriteHeader(http.StatusOK)
		}),
	)

	preflight := httptest.NewRequest(http.MethodOptions, "/api/v1/neon/tables", nil)
	preflight.Header.Set("Origin", "https://app.example.com")
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, preflight)

	if rec.Code != http.StatusNoContent {
		t.Fatalf("expected 204 on OPTIONS, got %d", rec.Code)
	}
	if got := rec.Header().Get("Access-Control-Allow-Origin"); got != "https://app.example.com" {
		t.Fatalf("expected allowed origin header, got %q", got)
	}

	disallowed := httptest.NewRequest(http.MethodGet, "/api/v1/neon/tables", nil)
	disallowed.Header.Set("Origin", "https://evil.example.com")
	rec2 := httptest.NewRecorder()
	h.ServeHTTP(rec2, disallowed)

	if got := rec2.Header().Get("Access-Control-Allow-Origin"); got != "" {
		t.Fatalf("expected empty CORS origin for disallowed origin, got %q", got)
	}
}

func TestRateLimit(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	h := middleware.Chain(
		http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.WriteHeader(http.StatusOK)
		}),
		middleware.RateLimit(ctx, true, 1, 2),
	)

	for i := range 2 {
		req := httptest.NewRequest(http.MethodGet, "/api/v1/rtdb/test", nil)
		req.RemoteAddr = "10.0.0.5:1234"
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		if rec.Code != http.StatusOK {
			t.Fatalf("request %d expected 200, got %d", i+1, rec.Code)
		}
	}

	limitedReq := httptest.NewRequest(http.MethodGet, "/api/v1/rtdb/test", nil)
	limitedReq.RemoteAddr = "10.0.0.5:1234"
	limitedRec := httptest.NewRecorder()
	h.ServeHTTP(limitedRec, limitedReq)
	if limitedRec.Code != http.StatusTooManyRequests {
		t.Fatalf("expected 429 on 3rd request, got %d", limitedRec.Code)
	}

	// /health harus bebas dari rate limit
	healthReq := httptest.NewRequest(http.MethodGet, "/health", nil)
	healthReq.RemoteAddr = "10.0.0.5:1234"
	healthRec := httptest.NewRecorder()
	h.ServeHTTP(healthRec, healthReq)
	if healthRec.Code != http.StatusOK {
		t.Fatalf("expected /health 200 even when rate-limited, got %d", healthRec.Code)
	}
}

func TestAuthModes(t *testing.T) {
	verifier := stubVerifier{
		fn: func(_ context.Context, token string) (middleware.AuthPrincipal, error) {
			if token == "valid.jwt.token" {
				return middleware.AuthPrincipal{UID: "user-1", Email: "u@example.com"}, nil
			}
			return middleware.AuthPrincipal{}, errors.New("invalid token")
		},
	}

	echoHandler := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		p, _ := middleware.GetAuthPrincipal(r.Context())
		response.JSON(w, http.StatusOK, "", p)
	})

	tests := []struct {
		name       string
		mode       config.AuthMode
		path       string
		apiKey     string
		bearer     string
		wantStatus int
		wantMethod string
	}{
		{
			name:       "api_key valid",
			mode:       config.AuthModeAPIKey,
			path:       "/api/v1/me",
			apiKey:     "secret-1",
			wantStatus: http.StatusOK,
			wantMethod: "api_key",
		},
		{
			name:       "api_key invalid",
			mode:       config.AuthModeAPIKey,
			path:       "/api/v1/me",
			apiKey:     "wrong",
			wantStatus: http.StatusUnauthorized,
		},
		{
			name:       "firebase valid",
			mode:       config.AuthModeFirebase,
			path:       "/api/v1/me",
			bearer:     "valid.jwt.token",
			wantStatus: http.StatusOK,
			wantMethod: "firebase",
		},
		{
			name:       "any accepts firebase",
			mode:       config.AuthModeAny,
			path:       "/api/v1/me",
			bearer:     "valid.jwt.token",
			wantStatus: http.StatusOK,
			wantMethod: "firebase",
		},
		{
			name:       "any accepts api_key",
			mode:       config.AuthModeAny,
			path:       "/api/v1/me",
			apiKey:     "secret-1",
			wantStatus: http.StatusOK,
			wantMethod: "api_key",
		},
		{
			name:       "both requires both",
			mode:       config.AuthModeBoth,
			path:       "/api/v1/me",
			apiKey:     "secret-1",
			wantStatus: http.StatusUnauthorized,
		},
		{
			name:       "both valid",
			mode:       config.AuthModeBoth,
			path:       "/api/v1/me",
			apiKey:     "secret-1",
			bearer:     "valid.jwt.token",
			wantStatus: http.StatusOK,
			wantMethod: "api_key+firebase",
		},
		{
			name:       "health bypasses auth",
			mode:       config.AuthModeBoth,
			path:       "/health",
			wantStatus: http.StatusOK,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			h := middleware.Auth(tc.mode, []string{"secret-1"}, verifier)(echoHandler)
			req := httptest.NewRequest(http.MethodGet, tc.path, nil)
			if tc.apiKey != "" {
				req.Header.Set("X-API-Key", tc.apiKey)
			}
			if tc.bearer != "" {
				req.Header.Set("Authorization", "Bearer "+tc.bearer)
			}
			rec := httptest.NewRecorder()
			h.ServeHTTP(rec, req)

			if rec.Code != tc.wantStatus {
				t.Fatalf("expected %d, got %d (%s)", tc.wantStatus, rec.Code, rec.Body.String())
			}
			if tc.wantMethod != "" {
				var env struct {
					OK   bool                     `json:"ok"`
					Data middleware.AuthPrincipal `json:"data"`
				}
				if err := json.Unmarshal(rec.Body.Bytes(), &env); err != nil {
					t.Fatalf("unmarshal response: %v", err)
				}
				if env.Data.Method != tc.wantMethod {
					t.Fatalf("expected method %q, got %q", tc.wantMethod, env.Data.Method)
				}
			}
		})
	}
}

func TestResponseCacheHitAndInvalidation(t *testing.T) {
	calls := 0
	h := middleware.ResponseCache(true, 2*time.Second, 10)(
		http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			calls++
			response.JSON(w, http.StatusOK, "", map[string]int{"calls": calls})
		}),
	)

	// 1st GET -> MISS
	req1 := httptest.NewRequest(http.MethodGet, "/api/v1/neon/tables", nil)
	rec1 := httptest.NewRecorder()
	h.ServeHTTP(rec1, req1)
	if rec1.Header().Get("X-Cache") != "MISS" || calls != 1 {
		t.Fatalf("expected MISS with 1 call, got X-Cache=%q calls=%d", rec1.Header().Get("X-Cache"), calls)
	}

	// 2nd GET -> HIT (calls tetap 1)
	req2 := httptest.NewRequest(http.MethodGet, "/api/v1/neon/tables", nil)
	rec2 := httptest.NewRecorder()
	h.ServeHTTP(rec2, req2)
	if rec2.Header().Get("X-Cache") != "HIT" || calls != 1 {
		t.Fatalf("expected HIT with 1 call, got X-Cache=%q calls=%d", rec2.Header().Get("X-Cache"), calls)
	}

	// Write ke /api/v1/neon/... meng-invalidate cache neon
	postReq := httptest.NewRequest(http.MethodPost, "/api/v1/neon/tables/devices", nil)
	postRec := httptest.NewRecorder()
	h.ServeHTTP(postRec, postReq)
	if calls != 2 {
		t.Fatalf("expected write to hit backend (calls=2), got %d", calls)
	}

	// 3rd GET -> MISS lagi karena cache ter-invalidate
	req3 := httptest.NewRequest(http.MethodGet, "/api/v1/neon/tables", nil)
	rec3 := httptest.NewRecorder()
	h.ServeHTTP(rec3, req3)
	if rec3.Header().Get("X-Cache") != "MISS" || calls != 3 {
		t.Fatalf("expected MISS after invalidation (calls=3), got X-Cache=%q calls=%d", rec3.Header().Get("X-Cache"), calls)
	}
}
