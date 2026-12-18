package program

import (
	"context"
	"fmt"
	"io"
	"log/slog"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/coder/websocket"
)

func TestApplicationLifecycle(t *testing.T) {
	logger := slog.Default()
	t.Cleanup(func() { slog.SetDefault(logger) })
	t.Chdir(t.TempDir())
	t.Setenv("DISCORD_TOKEN", "test-token")
	ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
	defer cancel()

	connected := make(chan struct{}, 1)
	gateway := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/api/v10/gateway/bot" {
			fmt.Fprintf(w, `{"url":"ws://%s"}`, r.Host)
			return
		}
		c, err := websocket.Accept(w, r, nil)
		if err != nil {
			t.Error(err)
			return
		}
		defer c.CloseNow()
		connected <- struct{}{}
		c.Read(ctx)
	}))
	defer gateway.Close()
	cfg := fmt.Sprintf(`{"discord_bot":{"api":%q}}`, gateway.URL+"/api")
	if err := os.WriteFile("config.json", []byte(cfg), 0o600); err != nil {
		t.Fatal(err)
	}
	app, err := NewApplication(ctx)
	if err != nil {
		t.Fatal(err)
	}

	addr := make(chan string, 1)
	app.Server.Addr = "127.0.0.1:0"
	app.Server.BaseContext = func(l net.Listener) context.Context {
		addr <- "http://" + l.Addr().String()
		return context.Background()
	}
	done := make(chan error, 1)
	go func() { done <- app.Run(ctx) }()
	var url string
	select {
	case url = <-addr:
	case err := <-done:
		t.Fatalf("startup: %v", err)
	case <-ctx.Done():
		t.Fatal("server did not start")
	}
	select {
	case <-connected:
	case <-ctx.Done():
		t.Fatal("gateway did not connect")
	}

	for _, tc := range []struct {
		path   string
		status int
	}{{"/", 200}, {"/unknown-123", 404}, {"/metrics", 200}} {
		req, err := http.NewRequestWithContext(ctx, http.MethodGet, url+tc.path, nil)
		if err != nil {
			t.Fatal(err)
		}
		resp, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		body, err := io.ReadAll(resp.Body)
		resp.Body.Close()
		if err != nil || resp.StatusCode != tc.status {
			t.Fatalf("%s: %d, %v", tc.path, resp.StatusCode, err)
		}
		if tc.path == "/metrics" {
			metrics := string(body)
			if !strings.Contains(metrics, "snorp_http_total_client_requests") || !strings.Contains(metrics, `path="unmatched"`) || strings.Contains(metrics, "unknown-123") {
				t.Error("expected API request count and bounded path labels")
			}
		}
	}
	cancel()
	select {
	case err := <-done:
		if err != nil {
			t.Fatal(err)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("application did not stop on cancellation")
	}
}
