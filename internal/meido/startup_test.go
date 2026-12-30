package meido

import (
	"testing"

	"github.com/bwmarrin/discordgo"
	"github.com/intrntsrfr/meido/pkg/utils"
	"github.com/stretchr/testify/require"
)

func TestMeidoGatewaySettings(t *testing.T) {
	cfg := utils.NewConfig()
	cfg.Set("shards", 3)

	meido := New(cfg, nil)
	sessions := meido.Bot.Discord.Sessions
	require.Len(t, sessions, 3)

	want := discordgo.IntentsGuilds | discordgo.IntentsDirectMessages
	for shard, session := range sessions {
		require.Equal(t, want, session.Real().Identify.Intents, "shard %d", shard)

		state := session.State()
		require.True(t, state.TrackRoles)
		require.True(t, state.TrackChannels)
		require.False(t, state.TrackMembers)
		require.False(t, state.TrackPresences)
		require.False(t, state.TrackVoice)
		require.Zero(t, state.MaxMessageCount)
	}
}
