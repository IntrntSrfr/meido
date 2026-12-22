package utility

import (
	"testing"

	"github.com/bwmarrin/discordgo"
	"github.com/intrntsrfr/meido/pkg/mio"
	"github.com/intrntsrfr/meido/pkg/mio/discord"
	"github.com/stretchr/testify/require"
)

func TestMembershipsAcrossShards(t *testing.T) {
	d := discord.NewDiscord("", 2, mio.NewDiscardLogger())
	for index, id := range []string{"123", "456"} {
		state := d.Sessions[index].State()
		state.TrackMembers = false
		require.NoError(t, state.GuildAdd(&discordgo.Guild{
			ID:          id,
			OwnerID:     "42",
			MemberCount: 30,
		}))
	}

	servers, memberships := getGuildCounts(d)
	require.Equal(t, 2, servers)
	require.Equal(t, 60, memberships)

	embed, err := serverEmbed(d, "456", "info")
	require.NoError(t, err)
	require.Contains(t, embed.Fields[0].Value, "<@42>")
	require.Equal(t, "30", embed.Fields[2].Value)

	for _, action := range []string{"icon", "banner", "splash"} {
		_, err := serverEmbed(d, "456", action)
		require.Error(t, err, action)
	}
}
