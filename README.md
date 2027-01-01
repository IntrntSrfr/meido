![Meido Logo](./assets/header.png)

# Meido

[![Go Report Card](https://goreportcard.com/badge/github.com/intrntsrfr/meido)](https://goreportcard.com/report/github.com/intrntsrfr/meido)
[![Go Reference](https://pkg.go.dev/badge/github.com/intrntsrfr/meido.svg)](https://pkg.go.dev/github.com/intrntsrfr/meido)

A multipurpose Discord bot written in Golang, using [DiscordGo](https://github.com/bwmarrin/discordgo/).

[Invite Meido to your server!](https://discordapp.com/oauth2/authorize?client_id=394162399348785152&scope=bot)

[Support server](https://discord.gg/KgMEGK3)

## Introduction

Meido (メイド), is a multipurpose Discord bot written in Golang, using [DiscordGo](https://github.com/bwmarrin/discordgo/).
Meido's main focus is to be a useful, helpful and fun bot for servers of all sizes. Meido provides simple yet effective
ways to help control a server, including warnings, timeouts and custom roles.
Simplicity and a good user experience is what I would like for Meido to aim for, and so I
hope she can be of service!

## Features

Meido contains several features that can be useful for running a server, as well as fun commands.

Features include:

* Moderation
  * Ban / Unban
  * Warnings and kicks
  * Timeouts
* Custom roles
* Search functions such as YouTube or images
* Utilities
  * Avatars and banners
  * User info
  * Server info
  * Colors
* Automatic media conversion
* Fishing for the boomer inside you (currently on a break)

The feature list will increase as time goes.
Some ideas for more features include:

* Gambling

Ideas for other features are more than welcome!

## Configuration

Meido reads `config.json` from the working directory. Use `--config path/to/config.json`
to select another file. Docker Compose mounts `cmd/meido/config.json` into the container.

```json
{
    "token": "your-discord-token",
    "db_url": "postgres://user:password@db:5432/meido?sslmode=disable",
    "shards": 1,
    "owner_ids": [],
    "dm_log_channels": [],
    "excluded_modules": [],
    "youtube_key": "",
    "open_weather_api_key": ""
}
```

Meido requires a Discord token and a PostgreSQL connection. The shard count
defaults to one and must be positive. The other fields are optional.
`DISCORD_TOKEN` overrides `token`. The database settings take precedence in this order.

1. `DATABASE_URL`
2. `DB_HOST`, `DB_PORT`, `DB_NAME`, `DB_USER` and `DB_PASSWORD` together
3. `db_url`
4. Legacy `connection_string`

The five-variable form keeps the existing `sslmode=disable` setting. A partial
set fails validation when no `DATABASE_URL` is provided.

Docker runs migrations before connecting the bot. Both use the same resolved
database URL. When running locally, pass `--migrations internal/database/migrations`
to enable this step with the `migrate` CLI on your path. Migrations require a
PostgreSQL URL. Legacy keyword connection strings still work without migrations.

## Configuring Mio gateway intents

Mio defaults to `discordgo.IntentsAllWithoutPrivileged`. Meido requests only
`IntentsGuilds` and `IntentsDirectMessages` on every shard. It tracks roles
and channels with member tracking, member chunking and message history disabled.
Use slash commands or the Apps menu in servers. Meido still receives DMs.

Pass a validated `mio.BotConfig` to the builder to select an exact mask.

```go
b, err := bot.NewBotBuilder(cfg.BotConfig).
    WithIntents(discordgo.IntentsGuilds | discordgo.IntentsGuildMessageReactions).
    Build()
if err != nil {
    return err
}
```

Direct callers can use
`discord.NewDiscord(token, shards, logger, discord.WithIntents(intents))`.
An explicit zero mask is supported. Builder `WithIntents` overrides every shard,
including sessions supplied with `WithDiscord`; without it, custom sessions keep
their existing mask. Configure intents before connecting.

To retain the previous default, explicitly select
`discordgo.IntentsAllWithoutPrivileged | discordgo.IntentsGuildMembers | discordgo.IntentMessageContent`.
The default guild-create handler only requests the full member list when Members
is enabled. Without that intent, cached member lists and statistics may be incomplete.
Features that read ordinary guild message content must explicitly enable Message
Content. Privileged intents must also be enabled for the application in the
[Discord Developer Portal](https://docs.discord.com/developers/events/gateway#privileged-intents).

### Member lookups and caching

For an interaction bot that needs guild roles and channels, use the following
settings before connecting.

```go
b, err := bot.NewBotBuilder(cfg.BotConfig).
    WithDefaultHandlers().
    WithIntents(discordgo.IntentsGuilds).
    WithCacheConfig(discord.CacheConfig{TrackRoles: true, TrackChannels: true}).
    WithMemberChunking(false).
    Build()
if err != nil {
    return err
}
```

Omitting `WithCacheConfig` preserves existing settings. New sessions keep up to
100 messages per channel and track members, roles and channels. Voice and
presence tracking are off. Supplying a config replaces all six settings on
every shard, including custom sessions. Direct callers can use
`discord.WithCacheConfig`. These settings control DiscordGo state tracking,
independently of which gateway events are received.

The default handlers request the full roster on guild creation only when
state, member tracking and the Members intent are enabled. Use
`WithMemberChunking(false)` to skip those requests while still receiving joins.

- `it.OptionMember("user")` combines the resolved user and partial guild member
  from an interaction. It returns an error if either is missing.
- `d.FetchMember(guildID, userID)` always uses REST. `d.CachedMember` only checks
  local state, which can be stale. `d.Member` checks state only when member
  updates are enabled and falls back to REST.
- `d.MemberHighestRole`, `d.MemberHighestRolePosition` and `d.MemberHighestColor`
  take a guild ID and member and use tracked guild roles. Check their errors
  before making authorization decisions. A missing role can mean incomplete
  state even when the member lookup succeeded.
