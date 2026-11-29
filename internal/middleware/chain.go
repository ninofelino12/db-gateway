package middleware

import "net/http"

// Middleware membungkus http.Handler untuk menambahkan cross-cutting concern.
type Middleware func(http.Handler) http.Handler

// Chain menggabungkan beberapa middleware berurutan dari luar ke dalam.
func Chain(h http.Handler, mws ...Middleware) http.Handler {
	for i := len(mws) - 1; i >= 0; i-- {
		if mws[i] != nil {
			h = mws[i](h)
		}
	}
	return h
}
