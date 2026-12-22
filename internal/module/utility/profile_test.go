package utility

import (
	"testing"

	"github.com/bwmarrin/discordgo"
	"github.com/intrntsrfr/meido/pkg/mio/discord"
	"github.com/intrntsrfr/meido/pkg/mio/discord/mocks"
	"github.com/stretchr/testify/require"
)

type profileSession struct {
	*mocks.DiscordSessionMock
	reply *discordgo.MessageSend
}

func (s *profileSession) ChannelMessageSendComplex(
	_ string,
	data *discordgo.MessageSend,
	_ ...discordgo.RequestOption,
) (*discordgo.Message, error) {
	s.reply = data
	return &discordgo.Message{}, nil
}

func TestProfilePrefixNotices(t *testing.T) {
	s := &profileSession{DiscordSessionMock: mocks.NewDiscordSession("", 1)}
	d := discord.NewTestDiscord(nil, s, nil)
	user := &discordgo.User{ID: "123", Username: "Alice", Avatar: "global", Banner: "banner"}
	member := &discordgo.Member{
		User:    user,
		GuildID: "guild",
		Avatar:  "local",
		Banner:  "local-banner",
	}
	msg := &discord.DiscordMessage{Discord: d, Sess: s, Message: &discordgo.Message{Author: user}}
	for _, kind := range []string{"avatar", "banner"} {
		replyProfile(msg, kind, user, nil)
		require.Contains(t, s.reply.Embed.Footer.Text, "/"+kind+" instead.")
		replyProfile(msg, kind, user, member)
		require.Contains(t, s.reply.Embed.Footer.Text, "/"+kind+" server:true")
		require.Contains(t, s.reply.Embed.Image.URL, "local")
	}
	member.Banner = ""
	replyProfile(msg, "banner", user, member)
	require.Nil(t, s.reply.Embed)
	require.Contains(t, s.reply.Content, "server banner")
}
