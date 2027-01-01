package bot

import (
	"testing"

	"github.com/bwmarrin/discordgo"
	"github.com/intrntsrfr/meido/pkg/mio"
	"github.com/intrntsrfr/meido/pkg/mio/discord"
	"github.com/intrntsrfr/meido/pkg/mio/test"
	"github.com/stretchr/testify/require"
)

func TestBotBuilderIntents(t *testing.T) {
	for _, custom := range []bool{false, true} {
		for _, tc := range []struct {
			name string
			mask discordgo.Intent
		}{
			{"zero", 0},
			{"guilds only", discordgo.IntentsGuilds},
			{
				"privileged opt in",
				discordgo.IntentsGuilds | discordgo.IntentsGuildMembers | discordgo.IntentMessageContent,
			},
		} {
			t.Run(tc.name+map[bool]string{false: "/new", true: "/custom"}[custom], func(t *testing.T) {
				cfg := test.NewTestConfig()
				cfg.Shards = 3
				b := NewBotBuilder(cfg).
					WithLogger(mio.NewDiscardLogger()).
					WithDefaultHandlers().WithIntents(tc.mask)
				if custom {
					b.WithDiscord(discord.NewDiscord("test", 3, mio.NewDiscardLogger(), discord.WithIntents(discordgo.IntentsAll)))
				}
				built, err := b.Build()
				require.NoError(t, err)
				for i, sess := range built.Discord.Sessions {
					if got := sess.Real().Identify.Intents; got != tc.mask {
						t.Errorf("shard %d intents = %v, want %v", i, got, tc.mask)
					}
				}
			})
		}
	}
}

func TestBotBuilderDefaultIntents(t *testing.T) {
	b, err := NewBotBuilder(test.NewTestConfig()).
		WithLogger(mio.NewDiscardLogger()).
		WithDefaultHandlers().
		Build()
	require.NoError(t, err)
	if got := b.Discord.Sess.Real().Identify.Intents; got != discordgo.IntentsAllWithoutPrivileged {
		t.Fatalf("default intents = %v, want non-privileged intents", got)
	}
}

func TestBotBuilderPreservesCustomIntents(t *testing.T) {
	d := discord.NewDiscord("test", 2, mio.NewDiscardLogger(), discord.WithIntents(discordgo.IntentsGuilds))
	b, err := NewBotBuilder(test.NewTestConfig()).
		WithDiscord(d).
		WithDefaultHandlers().
		Build()
	require.NoError(t, err)

	for i, sess := range b.Discord.Sessions {
		if got := sess.Real().Identify.Intents; got != discordgo.IntentsGuilds {
			t.Errorf("shard %d custom intents overwritten: %v", i, got)
		}
	}
}

func TestBuilderCacheAndChunking(t *testing.T) {
	logger := mio.NewDiscardLogger()
	d := discord.NewDiscord("test", 3, logger, discord.WithIntents(discordgo.IntentsGuildMembers))
	for _, sess := range d.Sessions {
		s := sess.Real()
		if s.State.MaxMessageCount != 100 || s.State.TrackVoice || s.State.TrackPresences ||
			!shouldRequestMembers(s, true) || shouldRequestMembers(s, false) {
			t.Fatal("unexpected default tracking or chunking")
		}
	}
	b, err := NewBotBuilder(test.NewTestConfig()).
		WithDiscord(d).
		WithDefaultHandlers().
		WithCacheConfig(discord.CacheConfig{TrackRoles: true, TrackChannels: true}).
		Build()
	require.NoError(t, err)

	for _, sess := range b.Discord.Sessions {
		s := sess.State()
		if s.MaxMessageCount != 0 || s.TrackMembers || !s.TrackRoles || !s.TrackChannels ||
			shouldRequestMembers(sess.Real(), true) {
			t.Fatal("cache override did not reach every shard")
		}
	}
	d.SetIntents(discordgo.IntentsGuilds)
	d.SetCacheConfig(discord.CacheConfig{TrackMembers: true})
	if shouldRequestMembers(d.Sess.Real(), true) {
		t.Fatal("chunking requires the members intent")
	}
}

func TestBotBuilderInvalidConfig(t *testing.T) {
	for _, cfg := range []mio.BotConfig{
		{Shards: 1},
		{Token: "test", Shards: 0},
		{Token: "test", Shards: -1},
	} {
		b, err := NewBotBuilder(cfg).Build()
		require.Error(t, err)
		require.Nil(t, b)
	}
}
