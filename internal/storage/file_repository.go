package storage

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strconv"

	"snorp/pkg/discord"
)

type Storage interface {
	SaveGuild(discord.Guild) error
	DeleteGuild(string) error
	SaveChannel(*discord.Channel, string) error
	DeleteChannel(string, string) error
	SaveMember(*discord.Member, string) error
	DeleteMember(string, string) error
	SaveRole(*discord.Role, string) error
	DeleteRole(string, string) error
}

type FileStorage struct {
	Path        string
	Permissions os.FileMode
}

func NewStorage(path string, permissions uint32) (*FileStorage, error) {
	perm := os.FileMode(permissions)
	if err := os.MkdirAll(path, perm); err != nil {
		return nil, err
	}
	return &FileStorage{Path: path, Permissions: perm}, nil
}

// Discord IDs are unsigned decimal snowflakes. Check them before using them
// as path components, especially for recursive guild removal.
func checkID(id string) error {
	if n, err := strconv.ParseUint(id, 10, 64); err != nil || n == 0 {
		return errors.New("invalid Discord ID")
	}
	return nil
}

func (fs *FileStorage) guildDir(guildID string) (string, error) {
	if err := checkID(guildID); err != nil {
		return "", fmt.Errorf("guild: %w", err)
	}
	return filepath.Join(fs.Path, "guild_"+guildID), nil
}

func (fs *FileStorage) SaveGuild(guild discord.Guild) error {
	dir, err := fs.guildDir(guild.ID)
	if err != nil {
		return err
	}
	if err := os.MkdirAll(dir, fs.Permissions); err != nil {
		return err
	}
	for _, channel := range guild.Channels {
		if err := fs.SaveChannel(channel, guild.ID); err != nil {
			return err
		}
	}
	for _, member := range guild.Members {
		if err := fs.SaveMember(member, guild.ID); err != nil {
			return err
		}
	}
	for _, role := range guild.Roles {
		if err := fs.SaveRole(role, guild.ID); err != nil {
			return err
		}
	}
	return nil
}

func (fs *FileStorage) DeleteGuild(guildID string) error {
	dir, err := fs.guildDir(guildID)
	if err != nil {
		return err
	}
	return os.RemoveAll(dir)
}

func (fs *FileStorage) recordPath(guildID, kind, id string) (string, error) {
	dir, err := fs.guildDir(guildID)
	if err != nil {
		return "", err
	}
	if err := checkID(id); err != nil {
		return "", fmt.Errorf("%s: %w", kind, err)
	}
	return filepath.Join(dir, kind+"_"+id), nil
}

func (fs *FileStorage) save(guildID, kind, id string, record any) error {
	path, err := fs.recordPath(guildID, kind, id)
	if err != nil {
		return err
	}
	// Individual events may arrive before the initial guild snapshot.
	if err := saveGob(path, record); !errors.Is(err, os.ErrNotExist) {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(path), fs.Permissions); err != nil {
		return err
	}
	return saveGob(path, record)
}

func (fs *FileStorage) remove(guildID, kind, id string) error {
	path, err := fs.recordPath(guildID, kind, id)
	if err != nil {
		return err
	}
	err = os.Remove(path + ".gob")
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	return err
}

func (fs *FileStorage) SaveChannel(channel *discord.Channel, guildID string) error {
	if channel == nil {
		return errors.New("missing channel")
	}
	return fs.save(guildID, "channel", channel.ID, channel)
}

func (fs *FileStorage) DeleteChannel(channelID string, guildID string) error {
	return fs.remove(guildID, "channel", channelID)
}

func (fs *FileStorage) SaveMember(member *discord.Member, guildID string) error {
	if member == nil {
		return errors.New("missing member")
	}
	return fs.save(guildID, "member", member.User.ID, member)
}

func (fs *FileStorage) DeleteMember(userID string, guildID string) error {
	return fs.remove(guildID, "member", userID)
}

func (fs *FileStorage) SaveRole(role *discord.Role, guildID string) error {
	if role == nil {
		return errors.New("missing role")
	}
	return fs.save(guildID, "role", role.ID, role)
}

func (fs *FileStorage) DeleteRole(roleID string, guildID string) error {
	return fs.remove(guildID, "role", roleID)
}
