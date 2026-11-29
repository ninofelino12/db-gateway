package middleware

import (
	"bytes"
	"net/http"
	"strings"
	"sync"
	"time"
)

type cacheEntry struct {
	status      int
	contentType string
	body        []byte
	expiresAt   time.Time
	createdAt   time.Time
}

type captureWriter struct {
	http.ResponseWriter
	status int
	buf    bytes.Buffer
}

func (cw *captureWriter) WriteHeader(code int) {
	cw.status = code
}

func (cw *captureWriter) Write(p []byte) (int, error) {
	if cw.status == 0 {
		cw.status = http.StatusOK
	}
	return cw.buf.Write(p)
}

// ResponseCache menyediakan in-memory TTL cache untuk request GET ke endpoint data gateway,
// serta otomatis meng-invalidate cache per backend saat terjadi operasi tulis (POST/PUT/PATCH/DELETE).
func ResponseCache(enabled bool, ttl time.Duration, maxEntries int) Middleware {
	if !enabled {
		return nil
	}

	var (
		mu      sync.RWMutex
		entries = make(map[string]cacheEntry)
	)

	invalidateBackend := func(prefix string) {
		if prefix == "" {
			return
		}
		mu.Lock()
		for k := range entries {
			if strings.HasPrefix(k, prefix) {
				delete(entries, k)
			}
		}
		mu.Unlock()
	}

	evictLocked := func(now time.Time) {
		for k, e := range entries {
			if now.After(e.expiresAt) {
				delete(entries, k)
			}
		}
		if len(entries) < maxEntries {
			return
		}
		var oldestKey string
		var oldestTime time.Time
		first := true
		for k, e := range entries {
			if first || e.createdAt.Before(oldestTime) {
				oldestKey = k
				oldestTime = e.createdAt
				first = false
			}
		}
		if oldestKey != "" {
			delete(entries, oldestKey)
		}
	}

	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			prefix := backendCachePrefix(r.URL.Path)
			if prefix == "" {
				next.ServeHTTP(w, r)
				return
			}

			// Operasi tulis meng-invalidate cache backend terkait jika sukses.
			if r.Method != http.MethodGet {
				rec := &statusRecorder{ResponseWriter: w, status: http.StatusOK}
				next.ServeHTTP(rec, r)
				if rec.status >= 200 && rec.status < 400 {
					invalidateBackend(prefix)
				}
				return
			}

			key := r.URL.RequestURI()
			bypass := strings.EqualFold(r.Header.Get("Cache-Control"), "no-cache")
			if !bypass {
				now := time.Now()
				mu.RLock()
				entry, ok := entries[key]
				mu.RUnlock()
				if ok && now.Before(entry.expiresAt) {
					if entry.contentType != "" {
						w.Header().Set("Content-Type", entry.contentType)
					}
					w.Header().Set("X-Cache", "HIT")
					w.WriteHeader(entry.status)
					_, _ = w.Write(entry.body)
					return
				}
			}

			cw := &captureWriter{ResponseWriter: w, status: http.StatusOK}
			next.ServeHTTP(cw, r)

			if cw.status == http.StatusOK {
				now := time.Now()
				ct := cw.Header().Get("Content-Type")
				bodyCopy := bytes.Clone(cw.buf.Bytes())

				mu.Lock()
				evictLocked(now)
				entries[key] = cacheEntry{
					status:      cw.status,
					contentType: ct,
					body:        bodyCopy,
					expiresAt:   now.Add(ttl),
					createdAt:   now,
				}
				mu.Unlock()
				w.Header().Set("X-Cache", "MISS")
			}

			w.WriteHeader(cw.status)
			_, _ = w.Write(cw.buf.Bytes())
		})
	}
}

func backendCachePrefix(path string) string {
	for _, p := range []string{"/api/v1/rtdb", "/api/v1/firestore", "/api/v1/neon"} {
		if path == p || strings.HasPrefix(path, p+"/") {
			return p
		}
	}
	return ""
}
