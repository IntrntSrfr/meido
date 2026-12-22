package moderation

import (
	"errors"
	"testing"

	"github.com/bwmarrin/discordgo"
	"github.com/intrntsrfr/meido/pkg/mio/discord"
	"github.com/intrntsrfr/meido/pkg/mio/discord/mocks"
	"github.com/stretchr/testify/require"
)

type banSession struct {
	*mocks.DiscordSessionMock
	lookupErr error
	attempted bool
}

func (s *banSession) User(id string, _ ...discordgo.RequestOption) (*discordgo.User, error) {
	return &discordgo.User{ID: id}, nil
}

func (s *banSession) GuildMember(gid, uid string, _ ...discordgo.RequestOption) (*discordgo.Member, error) {
	if s.lookupErr != nil {
		return nil, s.lookupErr
	}
	return &discordgo.Member{GuildID: gid, User: &discordgo.User{ID: uid}}, nil
}

func (s *banSession) GuildBanCreateWithReason(gid, uid, reason string, days int, _ ...discordgo.RequestOption) error {
	s.attempted = true
	return errors.New("stop before database writes")
}

func TestBanRequiresVerifiedMembership(t *testing.T) {
	for _, tc := range []struct {
		name        string
		err         error
		wantAttempt bool
	}{
		{"confirmed non-member", &discordgo.RESTError{Message: &discordgo.APIErrorMessage{Code: discordgo.ErrCodeUnknownMember}}, true},
		{"missing role state", nil, false},
		{"unavailable", errors.New("timeout"), false},
		{"unknown response", &discordgo.RESTError{}, false},
		{"missing access", &discordgo.RESTError{Message: &discordgo.APIErrorMessage{Code: 50001}}, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			s := &banSession{DiscordSessionMock: mocks.NewDiscordSession("", 1), lookupErr: tc.err}
			s.State().User = &discordgo.User{ID: "bot"}
			msg := &discord.DiscordMessage{Sess: s, Discord: discord.NewTestDiscord(nil, s, nil), Message: &discordgo.Message{
				Content: "m?ban 123", GuildID: "g", Author: &discordgo.User{ID: "author"}, Member: &discordgo.Member{},
			}}
			new(module).banCommand(msg)
			require.Equal(t, tc.wantAttempt, s.attempted)
		})
	}
}
