package receiver

import (
	"context"
	"encoding/gob"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"sync"
	"testing"
	"time"

	"snorp/internal/storage"
	"snorp/pkg/discord"
)

func TestGuildEvents(t *testing.T) {
	fs, err := storage.NewStorage(t.TempDir(), 0o700)
	if err != nil {
		t.Fatal(err)
	}
	s := NewDispatchService(nil, fs)
	send := func(event, data string) {
		t.Helper()
		if err := s.dispatchReader(t.Context(), discord.DispatchMessage{Type: event, Data: []byte(data)}); err != nil {
			t.Fatalf("%s: %v", event, err)
		}
	}
	dir := filepath.Join(fs.Path, "guild_1")
	read := func(name string, record any) {
		t.Helper()
		f, err := os.Open(filepath.Join(dir, name+".gob"))
		if err != nil {
			t.Fatal(err)
		}
		defer f.Close()
		if err := gob.NewDecoder(f).Decode(record); err != nil {
			t.Fatal(err)
		}
	}

	send("GUILD_CREATE", `{"id":"1"}`)
	send("CHANNEL_CREATE", `{"guild_id":"1","id":"2"}`)
	send("GUILD_MEMBER_ADD", `{"guild_id":"1","user":{"id":"3"}}`)
	send("GUILD_ROLE_CREATE", `{"guild_id":"1","role":{"id":"4"}}`)
	send("CHANNEL_UPDATE", `{"guild_id":"1","id":"2","name":"general"}`)
	send("GUILD_MEMBER_UPDATE", `{"guild_id":"1","user":{"id":"3"},"nick":"new"}`)
	send("GUILD_ROLE_UPDATE", `{"guild_id":"1","role":{"id":"4","name":"mod"}}`)
	send("GUILD_DELETE", `{"id":"1","unavailable":true}`)

	var channel discord.Channel
	var member discord.Member
	var role discord.Role
	read("channel_2", &channel)
	read("member_3", &member)
	read("role_4", &role)
	if channel.Name != "general" || member.Nick != "new" || role.Name != "mod" {
		t.Fatalf("unexpected cache: %q %q %q", channel.Name, member.Nick, role.Name)
	}

	send("CHANNEL_DELETE", `{"guild_id":"1","id":"2"}`)
	send("GUILD_MEMBER_REMOVE", `{"guild_id":"1","user":{"id":"3"}}`)
	send("GUILD_ROLE_DELETE", `{"guild_id":"1","role_id":"4"}`)
	if files, err := os.ReadDir(dir); err != nil || len(files) != 0 {
		t.Fatalf("expected empty guild directory: %v, %v", files, err)
	}
	send("GUILD_DELETE", `{"id":"1"}`)
	if _, err := os.Stat(dir); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("guild directory after removal: %v", err)
	}
}

func TestDispatchInOrder(t *testing.T) {
	fs, err := storage.NewStorage(t.TempDir(), 0o700)
	if err != nil {
		t.Fatal(err)
	}
	events := make(chan discord.DispatchMessage, 3)
	events <- discord.DispatchMessage{Type: "GUILD_CREATE", Data: []byte(`{"id":"1","roles":[{"id":"2"}]}`)}
	events <- discord.DispatchMessage{Type: "GUILD_ROLE_DELETE", Data: []byte(`{"guild_id":"1","role_id":"2"}`)}
	events <- discord.DispatchMessage{Type: "GUILD_ROLE_DELETE", Data: []byte(`{"guild_id":"1","role_id":"2","invalid":}`)}
	close(events)
	s := NewDispatchService(&discord.Discord{DispatchChan: events}, fs)
	s.ErrChan = make(chan error, len(events))
	var wg sync.WaitGroup
	s.Start(t.Context(), &wg)
	wg.Wait()
	if len(s.ErrChan) != 1 {
		t.Fatalf("got %d errors, want one malformed event", len(s.ErrChan))
	}
	var syntax *json.SyntaxError
	if err := <-s.ErrChan; !errors.As(err, &syntax) {
		t.Fatalf("expected JSON syntax error, got %v", err)
	}
	if _, err := os.Stat(filepath.Join(fs.Path, "guild_1", "role_2.gob")); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("deleted role was restored: %v", err)
	}
}

func TestDispatcherStopsWithNoErrorReader(t *testing.T) {
	ctx, cancel := context.WithTimeout(t.Context(), 3*time.Second)
	defer cancel()
	events := make(chan discord.DispatchMessage)
	s := NewDispatchService(&discord.Discord{DispatchChan: events}, nil)
	var wg sync.WaitGroup
	s.Start(ctx, &wg)
	select {
	case events <- discord.DispatchMessage{Type: "GUILD_CREATE", Data: []byte("{")}:
	case <-ctx.Done():
		t.Fatal("dispatcher did not receive event")
	}
	cancel()
	wg.Wait()
}
