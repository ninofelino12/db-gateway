package middleware

import (
	"context"
	"crypto/subtle"
	"net/http"
	"strings"

	"db-gateway/internal/config"
	"db-gateway/internal/response"
)

const authUserKey ctxKey = "auth_user"

// AuthPrincipal menyimpan identitas client atau user Firebase yang lolos autentikasi.
type AuthPrincipal struct {
	Method string `json:"method"`
	UID    string `json:"uid,omitempty"`
	Email  string `json:"email,omitempty"`
}

// TokenVerifier memverifikasi Firebase ID token dan mengembalikan klaim user.
type TokenVerifier interface {
	VerifyIDToken(ctx context.Context, token string) (AuthPrincipal, error)
}

// Auth memvalidasi API key dan/atau Firebase ID token sesuai AUTH_MODE.
func Auth(mode config.AuthMode, apiKeys []string, verifier TokenVerifier) Middleware {
	if mode == config.AuthModeOff {
		return nil
	}

	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if r.URL.Path == "/" || r.URL.Path == "/health" || r.URL.Path == "/ready" {
				next.ServeHTTP(w, r)
				return
			}

			reqID := GetRequestID(r.Context())
			apiKey := extractAPIKey(r)
			bearer := extractBearer(r)

			apiKeyOK := matchAPIKey(apiKey, apiKeys)

			switch mode {
			case config.AuthModeAPIKey:
				if !apiKeyOK {
					response.Fail(w, http.StatusUnauthorized, reqID, "unauthorized", "API key tidak valid atau tidak ditemukan")
					return
				}
				ctx := context.WithValue(r.Context(), authUserKey, AuthPrincipal{Method: "api_key"})
				next.ServeHTTP(w, r.WithContext(ctx))

			case config.AuthModeFirebase:
				principal, ok := verifyFirebase(r.Context(), verifier, bearer)
				if !ok {
					response.Fail(w, http.StatusUnauthorized, reqID, "unauthorized", "Firebase ID token tidak valid atau tidak ditemukan")
					return
				}
				ctx := context.WithValue(r.Context(), authUserKey, principal)
				next.ServeHTTP(w, r.WithContext(ctx))

			case config.AuthModeAny:
				if apiKeyOK {
					ctx := context.WithValue(r.Context(), authUserKey, AuthPrincipal{Method: "api_key"})
					next.ServeHTTP(w, r.WithContext(ctx))
					return
				}
				if principal, ok := verifyFirebase(r.Context(), verifier, bearer); ok {
					ctx := context.WithValue(r.Context(), authUserKey, principal)
					next.ServeHTTP(w, r.WithContext(ctx))
					return
				}
				response.Fail(w, http.StatusUnauthorized, reqID, "unauthorized", "membutuhkan API key atau Firebase ID token yang valid")

			case config.AuthModeBoth:
				if !apiKeyOK {
					response.Fail(w, http.StatusUnauthorized, reqID, "unauthorized", "API key tidak valid atau tidak ditemukan")
					return
				}
				principal, ok := verifyFirebase(r.Context(), verifier, bearer)
				if !ok {
					response.Fail(w, http.StatusUnauthorized, reqID, "unauthorized", "Firebase ID token tidak valid atau tidak ditemukan")
					return
				}
				principal.Method = "api_key+firebase"
				ctx := context.WithValue(r.Context(), authUserKey, principal)
				next.ServeHTTP(w, r.WithContext(ctx))

			default:
				response.Fail(w, http.StatusInternalServerError, reqID, "auth_misconfigured", "konfigurasi AUTH_MODE tidak dikenali")
			}
		})
	}
}

// GetAuthPrincipal mengambil identitas terautentikasi dari context.
func GetAuthPrincipal(ctx context.Context) (AuthPrincipal, bool) {
	p, ok := ctx.Value(authUserKey).(AuthPrincipal)
	return p, ok
}

func extractAPIKey(r *http.Request) string {
	if key := strings.TrimSpace(r.Header.Get("X-API-Key")); key != "" {
		return key
	}
	// Jika hanya Bearer digunakan dan AUTH_MODE=api_key, izinkan Bearer sebagai API key juga.
	if b := extractBearer(r); b != "" && !strings.Contains(b, ".") {
		return b
	}
	return ""
}

func extractBearer(r *http.Request) string {
	authHeader := strings.TrimSpace(r.Header.Get("Authorization"))
	if len(authHeader) > 7 && strings.EqualFold(authHeader[:7], "Bearer ") {
		return strings.TrimSpace(authHeader[7:])
	}
	return ""
}

func matchAPIKey(candidate string, validKeys []string) bool {
	if candidate == "" || len(validKeys) == 0 {
		return false
	}
	for _, k := range validKeys {
		if subtle.ConstantTimeCompare([]byte(candidate), []byte(k)) == 1 {
			return true
		}
	}
	return false
}

func verifyFirebase(ctx context.Context, verifier TokenVerifier, token string) (AuthPrincipal, bool) {
	if verifier == nil || token == "" {
		return AuthPrincipal{}, false
	}
	p, err := verifier.VerifyIDToken(ctx, token)
	if err != nil {
		return AuthPrincipal{}, false
	}
	if p.Method == "" {
		p.Method = "firebase"
	}
	return p, true
}
