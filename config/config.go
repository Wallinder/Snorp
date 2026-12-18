package config

import (
	"encoding/json"
	"fmt"
	"log/slog"
	"os"
	"strconv"
	"strings"

	"snorp/pkg/discord"
)

type Config struct {
	Bot     DiscordBot  `json:"discord_bot"`
	Storage StorageOpts `json:"storage"`
}

type DiscordBot struct {
	Permissions int64            `json:"permissions"`
	Gateway     string           `json:"gateway"`
	Api         string           `json:"api"`
	ApiVersion  string           `json:"api_version"`
	Identity    discord.Identity `json:"identity"`
}

type StorageOpts struct {
	FileStorage FileStorageOpts `json:"file"`
}

type FileStorageOpts struct {
	Path        string `json:"path"`
	Permissions uint32 `json:"permissions"`
}

// DirectoryMode interprets the digits in config.json as Unix permissions.
// JSON numbers cannot use Go's 0o prefix.
func (opts FileStorageOpts) DirectoryMode() (os.FileMode, error) {
	mode, err := strconv.ParseUint(strconv.FormatUint(uint64(opts.Permissions), 10), 8, 9)
	if err != nil {
		return 0, fmt.Errorf("invalid storage.file.permissions %d: use octal digits, e.g. 755", opts.Permissions)
	}
	return os.FileMode(mode), nil
}

func newDefaultConfig() *Config {
	return &Config{
		Bot: DiscordBot{
			Permissions: 2031514586918128,
			Api:         "https://discord.com/api",
			ApiVersion:  "10",
			Identity: discord.Identity{
				Properties: discord.IdentityProperties{
					Os:      "Linux",
					Browser: "https://github.com/Wallinder/Snorp",
					Device:  "Walle-Lab",
				},
				Presence: discord.Presence{
					Since: 0,
					Activities: []*discord.Activity{
						{
							Name: "🥜Jerkmate Ranked🥜",
							Type: 5,
						},
					},
					Status: "online",
					AFK:    false,
				},
				Compress:       false,
				LargeThreshold: 250,
				Intents:        3, // GUILDS | GUILD_MEMBERS
			},
		},
		Storage: StorageOpts{
			FileStorage: FileStorageOpts{
				Path:        "./storage",
				Permissions: 755,
			},
		},
	}
}

func (c *Config) readJsonConfig() error {
	fileContent, err := os.ReadFile("config.json")
	if err != nil {
		return err
	}
	return json.Unmarshal(fileContent, c)
}

func newSlogHandler() *slog.JSONHandler {
	return slog.NewJSONHandler(os.Stdout, &slog.HandlerOptions{
		ReplaceAttr: func(groups []string, a slog.Attr) slog.Attr {
			if a.Key == slog.TimeKey {
				return slog.String(a.Key, a.Value.Time().Format("2006-01-02 15:04:05"))
			}
			return a
		},
	})
}

func NewConfig() (*Config, error) {
	slog.SetDefault(slog.New(newSlogHandler()))
	config := newDefaultConfig()
	if err := config.readJsonConfig(); err != nil {
		return nil, fmt.Errorf("read config.json: %w", err)
	}
	if token, ok := os.LookupEnv("DISCORD_TOKEN"); ok {
		config.Bot.Identity.Token = token
	}
	config.Bot.Identity.Token = strings.TrimSpace(config.Bot.Identity.Token)
	if config.Bot.Identity.Token == "" {
		return nil, fmt.Errorf("missing Discord bot token: set DISCORD_TOKEN")
	}
	return config, nil
}
