package customrole

import (
	"database/sql"
	"testing"

	"github.com/bwmarrin/discordgo"
	"github.com/intrntsrfr/meido/pkg/mio"
	"github.com/intrntsrfr/meido/pkg/mio/bot"
	"github.com/intrntsrfr/meido/pkg/mio/discord"
	"github.com/intrntsrfr/meido/pkg/mio/discord/mocks"
	"github.com/intrntsrfr/meido/pkg/mio/test"
	"github.com/stretchr/testify/require"
)

type roleStore struct {
	ICustomRoleDB
	row *CustomRole
}

func (s *roleStore) GetCustomRole(gid, uid string) (*CustomRole, error) {
	if s.row == nil || s.row.UserID != uid || s.row.GuildID != gid {
		return nil, sql.ErrNoRows
	}

	row := *s.row
	return &row, nil
}

func (s *roleStore) CreateCustomRole(gid, uid, rid string) error {
	s.row = &CustomRole{UID: 1, GuildID: gid, UserID: uid, RoleID: rid}
	return nil
}

func (s *roleStore) UpdateCustomRole(row *CustomRole) error { s.row = row; return nil }

func (s *roleStore) DeleteCustomRole(uid int) error { s.row = nil; return nil }

type roleSession struct {
	*mocks.DiscordSessionMock
	edits []*discordgo.RoleParams
}

func (s *roleSession) GuildMember(gid, uid string, _ ...discordgo.RequestOption) (*discordgo.Member, error) {
	return &discordgo.Member{GuildID: gid, User: s.State().User, Roles: []string{"bot-role"}}, nil
}

func (s *roleSession) GuildRoleEdit(
	gid, rid string,
	data *discordgo.RoleParams,
	_ ...discordgo.RequestOption,
) (*discordgo.Role, error) {
	s.edits = append(s.edits, data)
	return &discordgo.Role{ID: rid}, nil
}

func TestRoleLifecycleWithoutMemberCache(t *testing.T) {
	s := &roleSession{DiscordSessionMock: mocks.NewDiscordSession("", 1)}
	s.State().User = &discordgo.User{ID: "bot"}
	s.State().TrackMembers = false
	role := &discordgo.Role{ID: "r", Name: "Blue", Position: 2}
	require.NoError(t, s.State().GuildAdd(&discordgo.Guild{
		ID:    "g",
		Roles: []*discordgo.Role{role, {ID: "bot-role", Position: 3}},
	}))
	b, err := bot.NewBotBuilder(test.NewTestConfig()).
		WithDiscord(discord.NewTestDiscord(nil, s, nil)).
		WithLogger(mio.NewDiscardLogger()).
		Build()
	require.NoError(t, err)
	m := New(b, nil, mio.NewDiscardLogger()).(*module)
	db := &roleStore{}
	m.db = db
	user := &discordgo.User{ID: "author"}
	other := &discordgo.User{ID: "other"}
	require.NoError(t, m.bind("g", user, &discordgo.Role{ID: "old"}))
	require.NoError(t, m.bind("g", user, role))
	require.Equal(t, "r", db.row.RoleID)

	embed, err := m.myRole("g", other, user, "view", "")
	require.NoError(t, err)
	require.Equal(t, "Blue", embed.Fields[0].Value)
	require.Nil(t, embed.Footer)

	_, err = m.myRole("g", other, user, "name", "forbidden")
	require.Error(t, err)

	_, err = m.myRole("g", user, nil, "color", "invalid")
	require.Error(t, err)
	require.Empty(t, s.edits)
	_, err = m.myRole("g", user, nil, "color", "c0ffee")
	require.NoError(t, err)
	require.Equal(t, 0xc0ffee, *s.edits[0].Color)
	_, err = m.myRole("g", user, nil, "name", "New Name")
	require.NoError(t, err)
	require.Equal(t, "New Name", s.edits[1].Name)
	role.Position = 3
	_, err = m.myRole("g", user, nil, "name", "Too High")
	require.Error(t, err)
	require.Len(t, s.edits, 2)
	require.NoError(t, m.unbind("g", user.ID))
	require.Nil(t, db.row)
}
