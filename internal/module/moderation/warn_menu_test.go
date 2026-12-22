package moderation

import (
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/bwmarrin/discordgo"
	"github.com/intrntsrfr/meido/pkg/mio/discord"
	"github.com/intrntsrfr/meido/pkg/mio/discord/mocks"
	"github.com/stretchr/testify/require"
)

type warningStore struct {
	IModerationDB
	selected int
	latest   int
}

func (db *warningStore) GetMemberWarnsIfActive(guildID, userID string) ([]*Warn, error) {
	return []*Warn{{UID: 4, Reason: "Spam"}, {UID: 12, Reason: "More spam"}}, nil
}

func (db *warningStore) ClearWarnings(guildID, target, owner string, selected, latest int) (int64, error) {
	db.selected = selected
	db.latest = latest
	return 1, nil
}

func TestWarningMenu(t *testing.T) {
	db := &warningStore{}
	m := &module{db: db}
	user := &discordgo.User{ID: "123", Username: "target"}

	menu, err := m.warningPrompt("guild", "owner", user, false)
	require.NoError(t, err)
	require.Len(t, menu.Components, 2)

	row := menu.Components[0].(*discordgo.ActionsRow)
	selectMenu := row.Components[0].(*discordgo.SelectMenu)
	require.Equal(t, "4", selectMenu.Options[0].Value)
	require.True(t, strings.HasPrefix(selectMenu.CustomID, "warn:remove:owner:123:12:"))

	menu, err = m.warningPrompt("guild", "owner", user, true)
	require.NoError(t, err)
	row = menu.Components[0].(*discordgo.ActionsRow)
	require.Len(t, row.Components, 2)
	require.Equal(t, "Clear warnings", row.Components[0].(*discordgo.Button).Label)
	require.Zero(t, db.latest)

	it := &discord.DiscordMessageComponent{
		DiscordInteraction: &discord.DiscordInteraction{
			Sess: mocks.NewDiscordSession("", 1),
			Interaction: &discordgo.Interaction{
				Type:    discordgo.InteractionMessageComponent,
				GuildID: "guild",
				Member:  &discordgo.Member{User: &discordgo.User{ID: "owner"}},
			},
		},
		RouteParams: discord.RouteParams{
			"action":  "remove",
			"target":  "123",
			"latest":  "12",
			"expires": "0",
		},
	}

	require.ErrorContains(t, m.handleWarningMenu(it), "expired")
	it.RouteParams["expires"] = strconv.FormatInt(time.Now().Add(time.Minute).Unix(), 10)
	it.Data.Values = []string{"13"}
	require.Error(t, m.handleWarningMenu(it))
	require.Zero(t, db.latest)

	it.Data.Values = []string{"4"}
	require.NoError(t, m.handleWarningMenu(it))
	require.Equal(t, 4, db.selected)
	require.Equal(t, 12, db.latest)
}
