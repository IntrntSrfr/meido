package discord

import (
	"errors"
	"testing"

	"github.com/bwmarrin/discordgo"
	"github.com/intrntsrfr/meido/pkg/mio"
	"github.com/stretchr/testify/require"
)

type memberSession struct {
	DiscordSession
	member *discordgo.Member
	err    error
	calls  int
}

func (s *memberSession) GuildMember(gid, uid string, opts ...discordgo.RequestOption) (*discordgo.Member, error) {
	s.calls++
	return s.member, s.err
}

func TestMemberLookupPolicy(t *testing.T) {
	d := NewDiscord("test", 2, mio.NewDiscardLogger())
	rest := &memberSession{DiscordSession: d.Sess, member: &discordgo.Member{Nick: "fresh"}}
	d.Sess = rest
	shard := d.Sessions[1]
	cached := &discordgo.Member{User: &discordgo.User{ID: "u"}, Nick: "cached"}
	require.NoError(t, shard.State().GuildAdd(&discordgo.Guild{ID: "g", Members: []*discordgo.Member{cached}}))

	got, err := d.CachedMember("g", "u")
	require.NoError(t, err)
	require.Equal(t, "cached", got.Nick)
	_, err = d.CachedMember("g", "missing")
	require.ErrorIs(t, err, discordgo.ErrStateNotFound)

	_, err = d.Member("", "u")
	require.ErrorIs(t, err, ErrMissingArgs)
	require.Zero(t, rest.calls)

	got, err = d.Member("g", "u")
	require.NoError(t, err)
	require.Same(t, rest.member, got)
	d.SetIntents(discordgo.IntentsGuildMembers)
	got, err = d.Member("g", "u")
	require.NoError(t, err)
	require.Equal(t, "cached", got.Nick)
	require.Equal(t, 1, rest.calls)

	got, err = d.FetchMember("g", "u")
	require.NoError(t, err)
	require.Same(t, rest.member, got)
	shard.State().TrackMembers = false
	rest.err = errors.New("unavailable")
	_, err = d.Member("g", "u")
	require.ErrorIs(t, err, rest.err)
	require.Equal(t, 3, rest.calls)
}

func TestMemberRolesWithoutMemberCache(t *testing.T) {
	d := NewDiscord("test", 1, mio.NewDiscardLogger(), WithCacheConfig(CacheConfig{TrackRoles: true}))
	s := d.Sess.State()
	roles := []*discordgo.Role{
		{ID: "g"},
		{ID: "low", Position: 1, Color: 123},
		{ID: "high", Position: 3},
		{ID: "middle", Position: 2, Color: 456},
	}
	require.NoError(t, s.GuildAdd(&discordgo.Guild{ID: "g", Roles: roles}))

	m := &discordgo.Member{Roles: []string{"middle", "low", "high"}}
	top, err := d.MemberHighestRole("g", m)
	require.NoError(t, err)
	require.Equal(t, "high", top.ID)
	color, err := d.MemberHighestColor("g", m)
	require.NoError(t, err)
	require.Equal(t, 456, color)
	require.Equal(t, "g", roles[0].ID)

	pos, err := d.MemberHighestRolePosition("g", &discordgo.Member{})
	require.NoError(t, err)
	require.Zero(t, pos)
	for _, invalid := range []*discordgo.Member{nil, {GuildID: "other"}, {Roles: []string{"low", "gone"}}} {
		_, err := d.MemberHighestRolePosition("g", invalid)
		require.Error(t, err)
	}

	s.TrackRoles = false
	_, err = d.MemberHighestRolePosition("g", m)
	require.Error(t, err)
}

func TestTargetRoleIsLowest(t *testing.T) {
	d := NewDiscord("test", 1, mio.NewDiscardLogger(), WithCacheConfig(CacheConfig{TrackRoles: true}))
	s := d.Sess.State()
	s.User = &discordgo.User{ID: "bot"}
	require.NoError(t, s.GuildAdd(&discordgo.Guild{
		ID:      "g",
		OwnerID: "owner",
		Roles:   []*discordgo.Role{{ID: "g"}, {ID: "staff", Position: 3}},
	}))
	rest := &memberSession{
		DiscordSession: d.Sess,
		member:         &discordgo.Member{Roles: []string{"staff"}},
	}

	d.Sess = rest
	msg := &DiscordMessage{
		Discord: d,
		Sess:    rest,
		Message: &discordgo.Message{
			GuildID: "g",
			Member:  &discordgo.Member{Roles: []string{"staff"}},
		},
	}

	target := &discordgo.Member{User: &discordgo.User{ID: "target"}}
	require.True(t, msg.TargetRoleIsLowest(target))
	require.Equal(t, 1, rest.calls)
	target.Roles = []string{"staff"}
	require.False(t, msg.TargetRoleIsLowest(target))

	target.Roles = []string{"missing"}
	require.False(t, msg.TargetRoleIsLowest(target))

	target.Roles = nil
	target.User.ID = "owner"
	require.False(t, msg.TargetRoleIsLowest(target))

	target.User.ID = "target"
	rest.err = errors.New("no bot member")
	require.False(t, msg.TargetRoleIsLowest(target))
}
