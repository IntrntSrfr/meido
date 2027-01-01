package bot

import (
	"github.com/bwmarrin/discordgo"
	"github.com/intrntsrfr/meido/pkg/mio"
	"github.com/intrntsrfr/meido/pkg/mio/discord"
	mutils "github.com/intrntsrfr/meido/pkg/mio/utils"
)

type BotBuilder struct {
	discord      *discord.Discord
	modules      *ModuleManager
	callbacks    *mutils.CallbackManager
	cooldowns    *mutils.CooldownManager
	eventHandler *EventHandler
	eventBus     *mio.EventBus

	config mio.BotConfig
	logger mio.Logger

	useDefaultHandlers    bool
	intents               *discordgo.Intent
	cache                 *discord.CacheConfig
	disableMemberChunking bool
}

func NewBotBuilder(config mio.BotConfig) *BotBuilder {
	return &BotBuilder{
		config: config,
		logger: mio.NewDefaultLogger().Named("Mio"),
	}
}

func (b *BotBuilder) WithDiscord(d *discord.Discord) *BotBuilder {
	b.discord = d
	return b
}

// WithIntents sets the exact gateway intent mask for every shard, including zero.
// It also overrides the intents of an instance supplied with WithDiscord.
// Without it, custom instances keep their intents and new instances use
// discordgo.IntentsAllWithoutPrivileged.
func (b *BotBuilder) WithIntents(intents discordgo.Intent) *BotBuilder {
	b.intents = &intents
	return b
}

// WithCacheConfig overrides the listed cache settings on all shards, including custom sessions.
func (b *BotBuilder) WithCacheConfig(cfg discord.CacheConfig) *BotBuilder {
	b.cache = &cfg
	return b
}

// WithMemberChunking controls automatic guild member requests by the default
// handlers. Requests default to enabled when member tracking and intent are both enabled.
func (b *BotBuilder) WithMemberChunking(enabled bool) *BotBuilder {
	b.disableMemberChunking = !enabled
	return b
}

func (b *BotBuilder) WithLogger(log mio.Logger) *BotBuilder {
	b.logger = log
	return b
}

func (b *BotBuilder) WithDefaultHandlers() *BotBuilder {
	b.useDefaultHandlers = true
	return b
}

func (b *BotBuilder) Build() (*Bot, error) {
	if err := b.config.Validate(); err != nil {
		return nil, err
	}

	if b.discord == nil {
		b.discord = discord.NewDiscord(b.config.Token, b.config.Shards, b.logger)
	}
	if b.intents != nil {
		b.discord.SetIntents(*b.intents)
	}
	if b.cache != nil {
		b.discord.SetCacheConfig(*b.cache)
	}
	if b.modules == nil {
		b.modules = NewModuleManager(b.logger)
	}
	if b.callbacks == nil {
		b.callbacks = mutils.NewCallbackManager()
	}
	if b.cooldowns == nil {
		b.cooldowns = mutils.NewCooldownManager()
	}
	if b.eventBus == nil {
		b.eventBus = mio.NewEventBus()
	}
	if b.eventHandler == nil {
		b.eventHandler = NewEventHandler(b.discord, b.modules, b.callbacks, b.eventBus, b.logger)
	}
	if b.useDefaultHandlers {
		b.discord.AddEventHandler(readyHandler(b.logger))
		b.discord.AddEventHandler(guildJoinHandler(b.logger, !b.disableMemberChunking))
		b.discord.AddEventHandler(guildLeaveHandler(b.logger))
		b.discord.AddEventHandler(memberChunkHandler(b.logger))
	}

	return &Bot{
		Discord:       b.discord,
		ModuleManager: b.modules,
		Callbacks:     b.callbacks,
		Cooldowns:     b.cooldowns,
		EventHandler:  b.eventHandler,
		EventBus:      b.eventBus,
		Config:        b.config,
		Logger:        b.logger,
	}, nil
}
