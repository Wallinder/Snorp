package receiver

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"

	"snorp/pkg/discord"
)

func (s *DispatcherService) interactionHandler(_ context.Context, interaction discord.Interaction) {
	switch interaction.Data.Name {
	}
}

func (s *DispatcherService) interactionCallback(ctx context.Context, interaction discord.Interaction, callback discord.InteractionCallback) error {
	uri := "/interactions/" + interaction.ID + "/" + interaction.Token + "/callback"

	data, err := json.Marshal(callback)
	if err != nil {
		return err
	}
	resp, err := s.Discord.NewDiscordRequestWithContext(ctx, http.MethodPost, uri, bytes.NewReader(data))
	if err != nil {
		// An HTTP error can include the full request URL and interaction token.
		if ctx.Err() != nil {
			return ctx.Err()
		}
		return errors.New("failed to send interaction callback")
	}
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return fmt.Errorf("interaction callback: HTTP %d", resp.StatusCode)
	}
	return nil
}
