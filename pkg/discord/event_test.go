package discord

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/coder/websocket"
	"github.com/coder/websocket/wsjson"
)

// Serve both gateway discovery and the WebSocket locally. Tests drive the
// server end of each connection directly, in protocol order.
type testGateway struct {
	*Discord
	ctx         context.Context
	cancel      context.CancelFunc
	connections chan *websocket.Conn
	done        chan error
}

func startGateway(t *testing.T, retries int) *testGateway {
	t.Helper()
	ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
	g := &testGateway{ctx: ctx, cancel: cancel, connections: make(chan *websocket.Conn), done: make(chan error, 1)}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/api/v10/gateway/bot" {
			if r.Header.Get("Authorization") != "Bot test-token" {
				t.Error("missing authorization")
			}
			fmt.Fprintf(w, `{"url":"ws://%s"}`, r.Host)
			return
		}
		if r.URL.Query().Get("v") != "10" || r.URL.Query().Get("encoding") != "json" {
			t.Error("missing Gateway query parameters")
		}
		conn, err := websocket.Accept(w, r, nil)
		if err != nil {
			t.Error(err)
			return
		}
		select {
		case g.connections <- conn:
		case <-ctx.Done():
			conn.CloseNow()
		}
	}))
	t.Cleanup(server.Close)
	t.Cleanup(cancel)
	d, err := NewDiscord(server.Client(), Identity{Token: "test-token"}, server.URL+"/api", "10")
	if err != nil {
		t.Fatal(err)
	}
	g.Discord = d
	g.Websocket.MaxRetries = retries
	go func() { g.done <- d.Run(ctx) }()
	return g
}

func (g *testGateway) connect(t *testing.T, ms int) *websocket.Conn {
	t.Helper()
	select {
	case c := <-g.connections:
		t.Cleanup(func() { c.CloseNow() })
		g.write(t, c, fmt.Sprintf(`{"op":10,"d":{"heartbeat_interval":%d}}`, ms))
		return c
	case err := <-g.done:
		t.Fatalf("unexpected gateway exit: %v", err)
	case <-g.ctx.Done():
		t.Fatal("timed out waiting for connection")
	}
	return nil
}

func (g *testGateway) write(t *testing.T, c *websocket.Conn, data string) {
	t.Helper()
	if err := c.Write(g.ctx, websocket.MessageText, []byte(data)); err != nil {
		t.Fatal(err)
	}
}

func (g *testGateway) read(t *testing.T, c *websocket.Conn, want int) json.RawMessage {
	t.Helper()
	var event DiscordPayload
	if err := wsjson.Read(g.ctx, c, &event); err != nil {
		t.Fatal(err)
	}
	if event.Op != want {
		t.Fatalf("got opcode %d, want %d", event.Op, want)
	}
	return event.D
}

func TestGatewayResume(t *testing.T) {
	g := startGateway(t, 1)
	c := g.connect(t, 60000)
	identity := g.read(t, c, IDENTIFY)
	if !strings.Contains(string(identity), `"shard":[0,1]`) {
		t.Fatalf("missing shard in %s", identity)
	}
	g.write(t, c, `{"op":1}`)
	if data := g.read(t, c, HEARTBEAT); string(data) != "null" {
		t.Fatalf("expected null before first sequence, got %s", data)
	}
	g.write(t, c, `{"op":11}`)
	g.write(t, c, fmt.Sprintf(`{"op":0,"s":1,"t":"READY","d":{"session_id":"abc","resume_gateway_url":%q}}`, g.Metadata.Url))
	g.write(t, c, `{"op":0,"s":2,"t":"GUILD_CREATE","d":{"name":"`+strings.Repeat("a", 40000)+`"}}`)
	select {
	case event := <-g.DispatchChan:
		if event.Type != "GUILD_CREATE" || len(event.Data) < 40000 {
			t.Fatal("incomplete guild snapshot")
		}
	case <-g.ctx.Done():
		t.Fatal("timed out waiting for snapshot")
	}
	g.write(t, c, `{"op":7}`)
	c = g.connect(t, 60000)
	var resume ResumeData
	if err := json.Unmarshal(g.read(t, c, RESUME), &resume); err != nil {
		t.Fatal(err)
	}
	if resume.SessionID != "abc" || resume.Seq != 2 || resume.Token != "test-token" {
		t.Fatalf("unexpected resume: %+v", resume)
	}
	g.write(t, c, `{"op":1}`)
	if data := g.read(t, c, HEARTBEAT); string(data) != "2" {
		t.Fatalf("expected most recent sequence, got %s", data)
	}
	g.cancel()
	if err := <-g.done; err != nil {
		t.Fatal(err)
	}
	if g.Websocket.Conn != nil {
		t.Fatal("connection not cleared")
	}
}

func TestGatewayInvalidSession(t *testing.T) {
	g := startGateway(t, 0)
	c := g.connect(t, 60000)
	g.read(t, c, IDENTIFY)
	g.write(t, c, fmt.Sprintf(`{"op":0,"s":12,"t":"READY","d":{"session_id":"abc","resume_gateway_url":%q}}`, g.Metadata.Url))
	g.write(t, c, `{"op":9,"d":false}`)
	if err := <-g.done; !errors.Is(err, errInvalidSession) {
		t.Fatalf("expected invalid session, got %v", err)
	}
	if g.Connection.Resume || g.ReadyData != nil || g.Connection.Seq != 0 {
		t.Fatal("kept stale resume state")
	}
}

func TestHeartbeatTimeout(t *testing.T) {
	g := startGateway(t, 0)
	c := g.connect(t, 25)
	g.read(t, c, IDENTIFY)
	g.read(t, c, HEARTBEAT)
	if err := <-g.done; !errors.Is(err, errHeartbeatTimeout) || !errors.Is(err, ErrBackoffExceeded) {
		t.Fatalf("unacknowledged heartbeat: %v", err)
	}
}

func TestGatewayFatalClose(t *testing.T) {
	g := startGateway(t, 3)
	c := g.connect(t, 60000)
	g.read(t, c, IDENTIFY)
	c.Close(DISALLOWED_INTENTS, "disallowed intents")
	if err := <-g.done; websocket.CloseStatus(err) != DISALLOWED_INTENTS || g.Websocket.ReconnectAttempts != 0 {
		t.Fatalf("expected a terminal close, got %v", err)
	}
}

func TestGatewayShutdownDuringRetry(t *testing.T) {
	g := startGateway(t, 3)
	c := g.connect(t, 0)
	select {
	case err := <-g.ErrorChan:
		if err == nil {
			t.Fatal("expected invalid heartbeat interval")
		}
	case <-g.ctx.Done():
		t.Fatal("no error during retry")
	}
	g.cancel()
	if err := <-g.done; err != nil {
		t.Fatal(err)
	}
	if g.Connection.Resume || g.Websocket.Conn != nil {
		t.Fatal("session retained before READY")
	}
	c.CloseNow()
}

func TestCommandsBeforeReady(t *testing.T) {
	if _, err := new(Discord).BulkOverwriteCommands(nil); err == nil {
		t.Fatal("expected a not-ready error")
	}
}
