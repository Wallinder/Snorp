package server

import (
	"log/slog"
	"net/http"
)

func defaults(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		next.ServeHTTP(w, r)

		// Bound both labels even for arbitrary paths and methods on a public port.
		method, path := r.Method, "unmatched"
		switch r.Pattern {
		case "GET /{$}":
			path = "/"
		case "GET /metrics":
			path = "/metrics"
		default:
			if method != http.MethodGet && method != http.MethodHead {
				method = "other"
			}
		}
		slog.Info("request", "method", method, "uri", path)
		TotalServerHttpRequests.WithLabelValues(method, path).Inc()
	})
}
