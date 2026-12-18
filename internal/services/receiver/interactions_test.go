package receiver

import (
	"bytes"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"snorp/internal/client"
	"snorp/pkg/discord"
)

func TestCallbackKeepsTokenOutOfLogsAndErrors(t *testing.T) {
	var logs bytes.Buffer
	logger := slog.Default()
	t.Cleanup(func() { slog.SetDefault(logger) })
	slog.SetDefault(slog.New(slog.NewTextHandler(&logs, nil)))
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/v10/interactions/42/private-token/callback" {
			t.Error("wrong callback route")
		}
		w.WriteHeader(http.StatusForbidden)
	}))
	defer server.Close()

	d := &discord.Discord{Api: server.URL, ApiVersion: "10", HttpClient: client.NewHttpClient()}
	s := NewDispatchService(d, nil)
	interaction := discord.Interaction{ID: "42", Token: "private-token"}
	err := s.interactionCallback(t.Context(), interaction, discord.InteractionCallback{})
	if err == nil || !strings.Contains(err.Error(), "403") {
		t.Fatalf("expected HTTP 403, got %v", err)
	}
	server.Close()
	err = s.interactionCallback(t.Context(), interaction, discord.InteractionCallback{})
	if err == nil || strings.Contains(err.Error(), interaction.Token) || strings.Contains(logs.String(), interaction.Token) {
		t.Fatal("expected a transport error without exposing the token")
	}
}
