package storage

import (
	"errors"
	"os"
	"path/filepath"
	"testing"

	"snorp/pkg/discord"
)

func TestDeleteMemberKeepsChannel(t *testing.T) {
	fs, err := NewStorage(t.TempDir(), 0o755)
	if err != nil {
		t.Fatal(err)
	}
	guild := discord.Guild{
		ID:       "1",
		Members:  []*discord.Member{{User: discord.User{ID: "2"}}},
		Channels: []*discord.Channel{{ID: "2"}},
	}
	if err := fs.SaveGuild(guild); err != nil {
		t.Fatal(err)
	}
	if err := fs.DeleteMember("2", guild.ID); err != nil {
		t.Fatal(err)
	}
	dir := filepath.Join(fs.Path, "guild_1")
	if _, err := os.Stat(filepath.Join(dir, "member_2.gob")); !errors.Is(err, os.ErrNotExist) {
		t.Errorf("member still present or unexpected error: %v", err)
	}
	if _, err := os.Stat(filepath.Join(dir, "channel_2.gob")); err != nil {
		t.Errorf("channel should survive: %v", err)
	}
	if err := fs.DeleteMember("2", guild.ID); err != nil {
		t.Errorf("replayed removal: %v", err)
	}
}

func TestFailedWritePreservesPreviousRecord(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "role_1")
	if err := saveGob(path, discord.Role{ID: "1", Name: "original"}); err != nil {
		t.Fatal(err)
	}
	if err := saveGob(path, make(chan int)); err == nil {
		t.Fatal("expected encoding failure")
	}
	var got discord.Role
	if err := readGob(path, &got); err != nil || got.Name != "original" {
		t.Fatalf("reading previous record: %q, %v", got.Name, err)
	}
	if files, err := os.ReadDir(dir); err != nil || len(files) != 1 {
		t.Fatalf("unexpected files after failed write: %v, %v", files, err)
	}
}

func TestMemberBeforeGuild(t *testing.T) {
	fs, err := NewStorage(filepath.Join(t.TempDir(), "cache", "data"), 0o700)
	if err != nil {
		t.Fatal(err)
	}
	user := discord.User{ID: "2", Collectibles: map[string]any{"badges": []any{"one"}}}
	if err := fs.SaveMember(&discord.Member{User: user}, "1"); err != nil {
		t.Fatal(err)
	}
	var member discord.Member
	if err := readGob(filepath.Join(fs.Path, "guild_1", "member_2"), &member); err != nil || member.User.ID != "2" {
		t.Fatalf("reading member: %q, %v", member.User.ID, err)
	}
}

func TestInvalidRecords(t *testing.T) {
	fs, err := NewStorage(t.TempDir(), 0o700)
	if err != nil {
		t.Fatal(err)
	}
	for name, err := range map[string]error{
		"invalid guild":  fs.DeleteGuild("1/../2"),
		"empty guild":    fs.SaveGuild(discord.Guild{}),
		"invalid member": fs.DeleteMember("../2", "1"),
		"empty role":     fs.SaveRole(&discord.Role{}, "1"),
		"nil role":       fs.SaveRole(nil, "1"),
		"nil member":     fs.SaveMember(nil, "1"),
		"nil channel":    fs.SaveChannel(nil, "1"),
	} {
		if err == nil {
			t.Errorf("%s: expected an error", name)
		}
	}
	if files, err := os.ReadDir(fs.Path); err != nil || len(files) != 0 {
		t.Fatalf("unexpected storage contents: %v, %v", files, err)
	}
}
