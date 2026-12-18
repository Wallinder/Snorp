package client

import (
	"log/slog"
	"net/http"
	"strings"
	"time"
)

func NewHttpClient() *http.Client {
	return &http.Client{
		CheckRedirect: nil,
		Timeout:       5 * time.Second,
		Transport: &CustomTransport{
			Next: http.DefaultTransport,
		},
	}
}

type CustomTransport struct {
	Next http.RoundTripper
}

func (ct *CustomTransport) RoundTrip(req *http.Request) (*http.Response, error) {
	// Raw interaction URLs carry a token. Only log and count route templates.
	route := "other"
	switch {
	case strings.HasSuffix(req.URL.Path, "/gateway/bot"):
		route = "/gateway/bot"
	case strings.HasSuffix(req.URL.Path, "/commands"):
		route = "/applications/{id}/commands"
	case strings.HasSuffix(req.URL.Path, "/callback"):
		route = "/interactions/{id}/{token}/callback"
	}
	slog.Info("client request", "method", req.Method, "url", route)
	TotalClientHttpRequests.WithLabelValues(req.Method, route).Inc()
	return ct.Next.RoundTrip(req)
}
