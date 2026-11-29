package middleware

import (
	"log/slog"
	"net/http"
	"runtime/debug"

	"db-gateway/internal/response"
)

// Recovery menangkap panic pada handler agar server tetap berjalan dan mengembalikan 500 JSON.
func Recovery(logger *slog.Logger) Middleware {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			defer func() {
				if rec := recover(); rec != nil {
					reqID := GetRequestID(r.Context())
					logger.Error("panic recovered",
						"request_id", reqID,
						"method", r.Method,
						"path", r.URL.Path,
						"panic", rec,
						"stack", string(debug.Stack()),
					)
					response.Fail(w, http.StatusInternalServerError, reqID, "internal_error", "terjadi kesalahan internal pada server")
				}
			}()
			next.ServeHTTP(w, r)
		})
	}
}
