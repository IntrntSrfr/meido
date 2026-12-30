package meido

import (
	"testing"
	"time"

	"github.com/bwmarrin/discordgo"
	"github.com/intrntsrfr/meido/internal/module/administration"
	"github.com/intrntsrfr/meido/internal/module/customrole"
	"github.com/intrntsrfr/meido/internal/module/fun"
	"github.com/intrntsrfr/meido/internal/module/moderation"
	"github.com/intrntsrfr/meido/internal/module/search"
	"github.com/intrntsrfr/meido/internal/module/utility"
	"github.com/intrntsrfr/meido/pkg/mio"
	"github.com/intrntsrfr/meido/pkg/mio/bot"
	"github.com/intrntsrfr/meido/pkg/mio/discord"
	"github.com/intrntsrfr/meido/pkg/mio/discord/mocks"
	"github.com/intrntsrfr/meido/pkg/utils"
	"github.com/stretchr/testify/require"
)

func migratedBot(t *testing.T) (*bot.Bot, *mocks.DiscordSessionMock) {
	t.Helper()
	cfg := utils.NewConfig()
	cfg.Set("shards", 1)
	logger := mio.NewDiscardLogger()
	session := mocks.NewDiscordSession("", 1)
	session.State().User = &discordgo.User{ID: "bot"}
	b := bot.NewBotBuilder(cfg).
		WithLogger(logger).
		WithDiscord(discord.NewTestDiscord(cfg, session, logger)).
		Build()

	for _, mod := range []bot.Module{
		administration.New(b, logger),
		fun.New(b, logger),
		utility.New(b, nil, logger),
		search.New(b, logger),
		moderation.New(b, nil, logger),
		customrole.New(b, nil, logger),
	} {
		b.RegisterModule(mod)
	}
	require.Len(t, b.Modules, 6)
	require.NoError(t, b.ValidateInteractions())
	return b, session
}

func dispatch(
	t *testing.T,
	b *bot.Bot,
	s *mocks.DiscordSessionMock,
	it *discordgo.Interaction,
	count int,
) []mocks.InteractionCall {
	t.Helper()
	before := len(s.InteractionCalls())
	b.EventHandler.HandleInteraction(&discord.DiscordInteraction{Sess: s, Discord: b.Discord, Interaction: it})
	require.Eventually(t, func() bool { return len(s.InteractionCalls()) >= before+count }, time.Second, time.Millisecond)

	return s.InteractionCalls()[before:]
}

func TestMigratedInteractionRegistrationAndPing(t *testing.T) {
	b, s := migratedBot(t)
	commands, components := 0, 0
	for _, mod := range b.Modules {
		commands += len(mod.ApplicationCommands())
		components += len(mod.MessageComponents())
	}
	require.Equal(t, 25, commands)
	require.Equal(t, 6, components)
	calls := dispatch(t, b, s, &discordgo.Interaction{
		Type: discordgo.InteractionApplicationCommand,
		User: &discordgo.User{ID: "owner"},
		Data: discordgo.ApplicationCommandInteractionData{Name: "ping", CommandType: discordgo.ChatApplicationCommand},
	}, 2)
	require.Equal(t, "Pong", calls[0].Response.Data.Content)
	require.Contains(t, *calls[1].Edit.Content, "Delay:")
}

func TestMigratedHelpNavigationAndOwnership(t *testing.T) {
	b, s := migratedBot(t)
	for _, tc := range []struct {
		id, user string
		values   []string
		denied   bool
	}{
		{
			id:     "help_module_select:owner",
			user:   "owner",
			values: []string{"Utility"},
		},
		{
			id:     "help_command_select:owner",
			user:   "owner",
			values: []string{"/ping"},
		},
		{id: "help_command_back:Utility:owner", user: "owner"},
		{id: "help_module_back:owner", user: "owner"},
		{id: "help_module_back:owner", user: "other", denied: true},
	} {
		calls := dispatch(t, b, s, &discordgo.Interaction{
			Type: discordgo.InteractionMessageComponent,
			User: &discordgo.User{ID: tc.user},
			Data: discordgo.MessageComponentInteractionData{CustomID: tc.id, Values: tc.values},
		}, 1)
		if tc.denied {
			require.Equal(t, discordgo.MessageFlagsEphemeral, calls[0].Response.Data.Flags)
		} else {
			require.Equal(t, discordgo.InteractionResponseUpdateMessage, calls[0].Response.Type)
			require.NotEmpty(t, calls[0].Response.Data.Embeds)
		}
	}
}

func TestUserInfoContextMenuInDM(t *testing.T) {
	b, s := migratedBot(t)
	calls := dispatch(t, b, s, &discordgo.Interaction{
		Type: discordgo.InteractionApplicationCommand,
		User: &discordgo.User{ID: "owner"},
		Data: discordgo.ApplicationCommandInteractionData{
			Name:        "info",
			CommandType: discordgo.UserApplicationCommand,
			TargetID:    "123",
			Resolved: &discordgo.ApplicationCommandInteractionDataResolved{
				Users: map[string]*discordgo.User{"123": {ID: "123", Username: "target"}},
			},
		},
	}, 1)
	require.NotEmpty(t, calls[0].Response.Data.Embeds)
}

func TestPhaseTwoCommandsCoexist(t *testing.T) {
	b, _ := migratedBot(t)
	for _, name := range []string{
		"avatar",
		"memberavatar",
		"banner",
		"memberbanner",
		"youtube",
		"image",
		"myrole",
		"setcustomrole",
		"removecustomrole",
		"listcustomroles",
		"ban",
		"unban",
		"hackban",
	} {
		_, err := b.FindCommand(name)
		require.NoError(t, err, name)
	}

	for name, opts := range map[string][]string{
		"avatar":     {"user", "server", "id"},
		"banner":     {"user", "server", "id"},
		"youtube":    {"query"},
		"image":      {"query"},
		"myrole":     {"view", "name", "color"},
		"customrole": {"set", "remove", "list"},
		"ban":        {"user", "days", "reason"},
		"unban":      {"id"},
		"hackban":    {"ids"},
	} {
		cmd, err := b.FindApplicationCommand(name)
		require.NoError(t, err)

		var got []string

		for _, opt := range cmd.Options {
			got = append(got, opt.Name)
		}
		require.Equal(t, opts, got, name)
	}
}

func TestPhaseTwoPermissions(t *testing.T) {
	b, s := migratedBot(t)
	for _, name := range []string{"ban", "unban", "hackban", "customrole"} {
		cmd, err := b.FindApplicationCommand(name)
		require.NoError(t, err)
		require.True(t, cmd.GuildOnly)
		require.Equal(t, cmd.UserPermissions, *cmd.DefaultMemberPermissions)

		if name != "customrole" {
			require.EqualValues(t, discordgo.PermissionBanMembers, cmd.BotPermissions)
		}

		calls := dispatch(t, b, s, &discordgo.Interaction{
			Type:    discordgo.InteractionApplicationCommand,
			GuildID: "g",
			Member:  &discordgo.Member{User: &discordgo.User{ID: "caller"}},
			Data:    discordgo.ApplicationCommandInteractionData{Name: name, CommandType: discordgo.ChatApplicationCommand},
		}, 1)
		require.Equal(t, discordgo.MessageFlagsEphemeral, calls[0].Response.Data.Flags)
		require.Contains(t, calls[0].Response.Data.Content, "permission")
	}
}

func TestPhaseTwoServerProfiles(t *testing.T) {
	b, s := migratedBot(t)
	for _, name := range []string{"avatar", "banner"} {
		data := discordgo.ApplicationCommandInteractionData{
			Name:        name,
			CommandType: discordgo.ChatApplicationCommand,
			Options: []*discordgo.ApplicationCommandInteractionDataOption{
				{
					Name:  "user",
					Type:  discordgo.ApplicationCommandOptionUser,
					Value: "123",
				},
				{
					Name:  "server",
					Type:  discordgo.ApplicationCommandOptionBoolean,
					Value: true,
				},
			},
			Resolved: &discordgo.ApplicationCommandInteractionDataResolved{
				Users:   map[string]*discordgo.User{"123": {ID: "123", Username: "target"}},
				Members: map[string]*discordgo.Member{"123": {Avatar: "avatarhash", Banner: "bannerhash"}},
			},
		}

		calls := dispatch(t, b, s, &discordgo.Interaction{
			Type:    discordgo.InteractionApplicationCommand,
			GuildID: "guild",
			Member:  &discordgo.Member{User: &discordgo.User{ID: "owner"}},
			Data:    data,
		}, 2)
		embed := (*calls[1].Edit.Embeds)[0]
		require.Contains(t, embed.Image.URL, "guilds/guild/users/123/"+name+"s/"+name+"hash")
		require.Nil(t, embed.Footer)
	}
}

func TestHelpPrefersSlashCommand(t *testing.T) {
	b, s := migratedBot(t)
	calls := dispatch(t, b, s, &discordgo.Interaction{
		Type: discordgo.InteractionApplicationCommand,
		User: &discordgo.User{ID: "owner"},
		Data: discordgo.ApplicationCommandInteractionData{
			Name:        "help",
			CommandType: discordgo.ChatApplicationCommand,
			Options: []*discordgo.ApplicationCommandInteractionDataOption{
				{
					Name:  "command",
					Type:  discordgo.ApplicationCommandOptionString,
					Value: "myrole",
				},
			},
		},
	}, 1)
	require.Contains(t, calls[0].Response.Data.Embeds[0].Description, "/myrole color hex")
}

func TestOwnerCommands(t *testing.T) {
	b, session := migratedBot(t)
	b.Config.Set("owner_ids", []string{"owner"})

	command := func(name, user string) *discordgo.Interaction {
		return &discordgo.Interaction{
			Type: discordgo.InteractionApplicationCommand,
			User: &discordgo.User{ID: user},
			Data: discordgo.ApplicationCommandInteractionData{
				Name:        name,
				CommandType: discordgo.ChatApplicationCommand,
				Options: []*discordgo.ApplicationCommandInteractionDataOption{
					{
						Name:  "command",
						Type:  discordgo.ApplicationCommandOptionString,
						Value: "/ping",
					},
				},
			},
		}
	}

	for _, name := range []string{"msg", "togglecommand"} {
		calls := dispatch(t, b, session, command(name, "other"), 1)
		require.Contains(t, calls[0].Response.Data.Content, "owner only")
	}

	calls := dispatch(t, b, session, command("togglecommand", "owner"), 1)
	require.Equal(t, "Disabled /ping.", calls[0].Response.Data.Content)

	calls = dispatch(t, b, session, command("ping", "other"), 1)
	require.Contains(t, calls[0].Response.Data.Content, "disabled")

	prefix, err := b.FindCommand("ping")
	require.NoError(t, err)
	require.True(t, prefix.Enabled)
}

func TestPhaseThreeRegistration(t *testing.T) {
	b, _ := migratedBot(t)

	for _, name := range []string{
		"lockdown",
		"unlock",
		"filterword",
		"filterwordlist",
		"clearfilter",
		"setautorole",
		"removeautorole",
		"test",
		"prune",
		"convert",
	} {
		_, err := b.FindCommand(name)
		require.Error(t, err, name)
	}

	for name, expected := range map[string][]string{
		"kick":          {"user", "reason"},
		"mute":          {"user", "duration", "reason"},
		"unmute":        {"user"},
		"warn":          {"add", "remove", "clear", "log", "count", "settings"},
		"server":        {"info", "icon", "banner", "splash"},
		"idtimestamp":   {"id"},
		"invite":        nil,
		"weather":       {"city"},
		"msg":           {"channel", "message"},
		"togglecommand": {"command"},
	} {
		cmd, err := b.FindApplicationCommand(name)
		require.NoError(t, err, name)

		var names []string

		for _, option := range cmd.Options {
			names = append(names, option.Name)
		}
		require.Equal(t, expected, names, name)
	}
}

func TestWarningPermissions(t *testing.T) {
	b, session := migratedBot(t)
	for _, action := range []string{"add", "remove", "clear", "log", "settings"} {
		data := discordgo.ApplicationCommandInteractionData{
			Name:        "warn",
			CommandType: discordgo.ChatApplicationCommand,
			Options: []*discordgo.ApplicationCommandInteractionDataOption{
				{Name: action, Type: discordgo.ApplicationCommandOptionSubCommand},
			},
		}

		calls := dispatch(t, b, session, &discordgo.Interaction{
			Type:    discordgo.InteractionApplicationCommand,
			GuildID: "guild",
			Member:  &discordgo.Member{User: &discordgo.User{ID: "caller"}},
			Data:    data,
		}, 1)
		require.Contains(t, calls[0].Response.Data.Content, "permission", action)
	}
}

func TestHelpListsOnlyApplicationCommands(t *testing.T) {
	b, session := migratedBot(t)
	data := discordgo.MessageComponentInteractionData{
		CustomID: "help_module_select:owner",
		Values:   []string{"Utility"},
	}

	calls := dispatch(t, b, session, &discordgo.Interaction{
		Type: discordgo.InteractionMessageComponent,
		User: &discordgo.User{ID: "owner"},
		Data: data,
	}, 1)

	description := calls[0].Response.Data.Embeds[0].Description
	require.Contains(t, description, "/avatar")
	require.Contains(t, description, "Apps → info")
	require.NotContains(t, description, "memberavatar")
}
