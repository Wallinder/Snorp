# Snorp

Snorp is a Discord bot written in Go. It listens for [Discord Gateway events](https://docs.discord.com/developers/events/gateway-events), saves channel, member and role records to disk, and exposes Prometheus metrics.

The bot currently works in the background. To see it in action, rename a channel in a test server and watch its local record change. The interaction handler has no slash commands yet.

## Run locally

1. Install [Go](https://go.dev/dl/) 1.26.3 or newer. The minimum version is in [go.mod](go.mod).
2. Create a bot in the [Discord Developer Portal](https://discord.com/developers/applications) and install it in a test server you manage.
3. On the **Bot** page, enable **Server Members Intent** under **Privileged Gateway Intents**. Snorp requests `GUILDS` and `GUILD_MEMBERS` by default. See [Discord's intent guide](https://docs.discord.com/developers/events/gateway#gateway-intents) if you change this setting.
4. Clone the repository and run Snorp from its root so it can find [config.json](config.json).

```sh
git clone https://github.com/Wallinder/Snorp.git
cd Snorp
go mod download
```

Set `DISCORD_TOKEN` to the raw bot token, without the `Bot ` prefix. Keep it out of source control. These commands prompt for the token without putting it in shell history.

**Bash**

```bash
read -rsp "Discord bot token " DISCORD_TOKEN
echo
export DISCORD_TOKEN
go run ./cmd/snorp
```

**PowerShell 7.1+**

```powershell
$env:DISCORD_TOKEN = Read-Host "Discord bot token" -MaskInput
go run ./cmd/snorp
```

Press **Ctrl+C** to stop Snorp.

## Check the running bot

Snorp listens on `:8080`. Keep this unauthenticated HTTP port on a trusted network.

| Endpoint | What to expect |
| --- | --- |
| [GET /](http://localhost:8080/) | An empty `200 OK` response while the HTTP server is running. Discord connectivity is separate. |
| [GET /metrics](http://localhost:8080/metrics) | Prometheus counters for Gateway messages, dispatches, disconnects and HTTP requests. |

After renaming a channel, look for `CHANNEL_UPDATE` in `snorp_websocket_total_received_dispatch_messages` and check the file timestamp under `storage/guild_<guild-id>/`.

## Configuration and storage

| Key in `config.json` | Default | Purpose |
| --- | --- | --- |
| `discord_bot.identity.intents` | `3` | Subscribe to guild and member events. |
| `discord_bot.identity.presence` | See [config.json](config.json) | Customize the bot's visible activity and status. |
| `storage.file.path` | `./storage` | Directory for the local cache. Relative paths use the working directory. |
| `storage.file.permissions` | `755` | Unix permission digits for new directories, subject to the process umask. |

Each guild has its own directory. Snorp writes Go [gob](https://pkg.go.dev/encoding/gob) files named `channel_<id>.gob`, `member_<id>.gob` and `role_<id>.gob`. It processes events in order, replaces records on updates and removes them on deletion. A temporary guild outage keeps the cache intact. Removing the bot from a guild deletes that guild's directory when the removal event arrives.

This cache contains Discord user data. Use a dedicated directory, keep it private and leave it out of Git. Its contents reflect the events Discord delivered and may include only a subset of members in larger servers. No database setup is required.

## Troubleshooting

| Symptom | What to check |
| --- | --- |
| `missing Discord bot token` or `HTTP 401` | Set a current bot token in the same shell that starts Snorp. |
| Gateway close code `4014` | Check that the [requested intents](https://docs.discord.com/developers/topics/opcodes-and-status-codes#gateway-gateway-close-event-codes) match those enabled for the bot. |
| `read config.json` | Check your working directory and JSON syntax. |
| `start HTTP server` | Check whether another process is listening on port 8080. |

## Development

```sh
go build ./...
go vet ./...
go test ./...
go test -race ./...
```

The tests use temporary directories and local HTTP and WebSocket servers. They need no Discord credentials. The race detector requires a supported C toolchain.

Start with [the entry point](cmd/snorp/main.go), [Gateway client](pkg/discord/event.go), [dispatcher](internal/services/receiver/dispatcher.go) or [file repository](internal/storage/file_repository.go). Run `go fmt ./...` and include a regression test when fixing a bug.
