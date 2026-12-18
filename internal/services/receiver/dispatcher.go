package receiver

import (
	"context"
	"encoding/json"
	"fmt"
	"sync"

	"snorp/internal/storage"
	"snorp/pkg/discord"
)

type DispatcherService struct {
	Discord *discord.Discord
	Storage storage.Storage
	ErrChan chan error
}

func NewDispatchService(discord *discord.Discord, storage storage.Storage) *DispatcherService {
	return &DispatcherService{
		Discord: discord,
		Storage: storage,
		ErrChan: make(chan error),
	}
}

func (s *DispatcherService) Start(ctx context.Context, wg *sync.WaitGroup) {
	// Apply events in Gateway order so that a slow guild snapshot cannot
	// overwrite a newer change or resurrect a deleted record.
	wg.Go(func() {
		for {
			select {
			case <-ctx.Done():
				return
			case message, ok := <-s.Discord.DispatchChan:
				if !ok {
					return
				}
				if err := s.dispatchReader(ctx, message); err != nil {
					select {
					case s.ErrChan <- fmt.Errorf("%s: %w", message.Type, err):
					case <-ctx.Done():
						return
					}
				}
			}
		}
	})
}

func (s *DispatcherService) dispatchReader(ctx context.Context, message discord.DispatchMessage) error {
	switch message.Type {
	case "GUILD_CREATE":
		var guild discord.Guild
		if err := json.Unmarshal(message.Data, &guild); err != nil {
			return err
		}
		if !guild.Unavailable {
			return s.Storage.SaveGuild(guild)
		}

	case "GUILD_DELETE":
		var guild discord.UnavailableGuild
		if err := json.Unmarshal(message.Data, &guild); err != nil {
			return err
		}
		// Outages also produce GUILD_DELETE, with unavailable set to true.
		if !guild.Unavailable {
			return s.Storage.DeleteGuild(guild.ID)
		}

	case "GUILD_MEMBER_ADD", "GUILD_MEMBER_UPDATE":
		var member discord.Member
		if err := json.Unmarshal(message.Data, &member); err != nil {
			return err
		}
		return s.Storage.SaveMember(&member, member.GuildID)

	case "GUILD_MEMBER_REMOVE":
		var event discord.GuildMemberRemove
		if err := json.Unmarshal(message.Data, &event); err != nil {
			return err
		}
		return s.Storage.DeleteMember(event.User.ID, event.GuildID)

	case "GUILD_ROLE_CREATE", "GUILD_ROLE_UPDATE":
		var event discord.GuildRoleCreate
		if err := json.Unmarshal(message.Data, &event); err != nil {
			return err
		}
		return s.Storage.SaveRole(event.Role, event.GuildID)

	case "GUILD_ROLE_DELETE":
		var event discord.GuildRoleDelete
		if err := json.Unmarshal(message.Data, &event); err != nil {
			return err
		}
		return s.Storage.DeleteRole(event.RoleID, event.GuildID)

	case "CHANNEL_CREATE", "CHANNEL_UPDATE", "CHANNEL_DELETE":
		var channel discord.Channel
		if err := json.Unmarshal(message.Data, &channel); err != nil {
			return err
		}
		if channel.GuildID == "" {
			return nil // Direct messages have no guild cache.
		}
		if message.Type == "CHANNEL_DELETE" {
			return s.Storage.DeleteChannel(channel.ID, channel.GuildID)
		}
		return s.Storage.SaveChannel(&channel, channel.GuildID)

	case "INTERACTION_CREATE":
		var interaction discord.Interaction
		if err := json.Unmarshal(message.Data, &interaction); err != nil {
			return err
		}
		s.interactionHandler(ctx, interaction)
	}
	return nil
}
