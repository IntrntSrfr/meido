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
ways to help control a server. It has several commands used for moderation, such as a word filter, warning system,
autoroles and userroles. Simplicity and a good user experience is what I would like for Meido to aim for, and so I
hope she can be of service!

## Features

Meido contains several features that can be useful for running a server, as well as fun commands.

Features include:

* Moderation
  * Ban / Unban
  * Filter and warns
  * Lockdowns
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
* Autoroles

Ideas for other features are more than welcome!

## Configuring mio gateway intents

Mio defaults to `discordgo.IntentsAllWithoutPrivileged`. Applications must now
explicitly opt in to privileged intents; Meido itself retains its existing
Members and Message Content intents.

Select an exact mask when building a bot:

```go
b := bot.NewBotBuilder(config).
    WithIntents(discordgo.IntentsGuilds | discordgo.IntentsGuildMessageReactions).
    Build()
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
