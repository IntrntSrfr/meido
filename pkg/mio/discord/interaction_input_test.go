package discord

import (
	"testing"

	"github.com/bwmarrin/discordgo"
	"github.com/stretchr/testify/require"
)

func TestLocalOptionsAndResolvedEntities(t *testing.T) {
	user := &discordgo.User{ID: "u"}
	role := &discordgo.Role{ID: "r"}
	channel := &discordgo.Channel{ID: "c"}
	attachment := &discordgo.MessageAttachment{ID: "a"}
	command := &DiscordApplicationCommand{
		Data: discordgo.ApplicationCommandInteractionData{
			Name: "permissions",
			Resolved: &discordgo.ApplicationCommandInteractionDataResolved{
				Users:       map[string]*discordgo.User{"u": user},
				Roles:       map[string]*discordgo.Role{"r": role},
				Channels:    map[string]*discordgo.Channel{"c": channel},
				Attachments: map[string]*discordgo.MessageAttachment{"a": attachment},
			},
			Options: []*discordgo.ApplicationCommandInteractionDataOption{
				{
					Name: "user",
					Type: discordgo.ApplicationCommandOptionSubCommandGroup,
					Options: []*discordgo.ApplicationCommandInteractionDataOption{
						{
							Name: "get",
							Type: discordgo.ApplicationCommandOptionSubCommand,
							Options: []*discordgo.ApplicationCommandInteractionDataOption{
								{
									Name:  "target",
									Type:  discordgo.ApplicationCommandOptionUser,
									Value: "u",
								},
								{
									Name:  "role",
									Type:  discordgo.ApplicationCommandOptionRole,
									Value: "r",
								},
								{
									Name:  "channel",
									Type:  discordgo.ApplicationCommandOptionChannel,
									Value: "c",
								},
								{
									Name:  "file",
									Type:  discordgo.ApplicationCommandOptionAttachment,
									Value: "a",
								},
								{
									Name:  "text",
									Type:  discordgo.ApplicationCommandOptionString,
									Value: "hello",
								},
								{
									Name:  "count",
									Type:  discordgo.ApplicationCommandOptionInteger,
									Value: float64(3),
								},
								{
									Name:  "ratio",
									Type:  discordgo.ApplicationCommandOptionNumber,
									Value: 1.5,
								},
								{
									Name:  "flag",
									Type:  discordgo.ApplicationCommandOptionBoolean,
									Value: true,
								},
							},
						},
					},
				},
			},
		},
	}
	require.Equal(t, "permissions:user:get", command.CommandPath())
	require.False(t, command.HasOption("user:get:target"))
	gotUser, err := command.OptionUser("target")
	require.NoError(t, err)
	require.Same(t, user, gotUser)
	gotRole, err := command.OptionRole("role")
	require.NoError(t, err)
	require.Same(t, role, gotRole)
	gotChannel, err := command.OptionChannel("channel")
	require.NoError(t, err)
	require.Same(t, channel, gotChannel)
	gotAttachment, err := command.OptionAttachment("file")
	require.NoError(t, err)
	require.Same(t, attachment, gotAttachment)
	text, err := command.OptionString("text")
	require.NoError(t, err)
	require.Equal(t, "hello", text)
	count, err := command.OptionInt("count")
	require.NoError(t, err)
	require.Equal(t, int64(3), count)
	ratio, err := command.OptionNumber("ratio")
	require.NoError(t, err)
	require.Equal(t, 1.5, ratio)
	flag, err := command.OptionBool("flag")
	require.NoError(t, err)
	require.True(t, flag)
	_, err = command.OptionString("missing")
	require.ErrorContains(t, err, "missing")
	_, err = command.OptionBool("text")
	require.Error(t, err)
	opt, _ := command.Option("count")
	opt.Value = 1.5
	_, err = command.OptionInt("count")
	require.Error(t, err)
	command.Data.Resolved = nil
	_, err = command.OptionUser("target")
	require.ErrorContains(t, err, "not resolved")
	opt, _ = command.Option("text")
	opt.Value = true
	_, err = command.OptionString("text")
	require.Error(t, err)
}

func TestModalTextAndParams(t *testing.T) {
	it := &DiscordModalSubmit{
		RouteParams: RouteParams{"page": "12"},
		Data: discordgo.ModalSubmitInteractionData{
			Components: []discordgo.MessageComponent{
				&discordgo.ActionsRow{
					Components: []discordgo.MessageComponent{
						&discordgo.TextInput{CustomID: "body", Value: "hello"},
						discordgo.TextInput{CustomID: "empty", Value: " "},
					},
				},
			},
		},
	}
	text, err := it.RequiredText("body")
	require.NoError(t, err)
	require.Equal(t, "hello", text)
	_, err = it.RequiredText("empty")
	require.Error(t, err)
	_, err = it.Text("missing")
	require.Error(t, err)
	page, err := it.ParamInt("page")
	require.NoError(t, err)
	require.Equal(t, 12, page)
	_, err = it.ParamInt("missing")
	require.Error(t, err)
	it.RouteParams["page"] = "bad"
	_, err = it.ParamInt("page")
	require.Error(t, err)
	it.Data.Components = []discordgo.MessageComponent{&discordgo.Button{CustomID: "body"}}
	_, err = it.Text("body")
	require.Error(t, err)
}

func TestAutocompleteSuggestionLimit(t *testing.T) {
	base, s := responseFixture(discordgo.InteractionApplicationCommandAutocomplete)
	it := &DiscordAutocomplete{
		DiscordApplicationCommand: &DiscordApplicationCommand{
			DiscordInteraction: base,
			Data: discordgo.ApplicationCommandInteractionData{
				Options: []*discordgo.ApplicationCommandInteractionDataOption{{Name: "query", Value: "he", Focused: true}},
			},
		},
	}
	require.Equal(t, "he", it.FocusedValue())
	require.NoError(t, it.SuggestStrings(make([]string, 30)...))
	require.Len(t, s.InteractionCalls()[0].Response.Data.Choices, 25)
	require.Equal(t, ResponseAutocomplete, it.ResponseState())
}

func TestOptionMember(t *testing.T) {
	user := &discordgo.User{ID: "u"}
	partial := &discordgo.Member{Nick: "nick", Roles: []string{"role"}}
	resolved := &discordgo.ApplicationCommandInteractionDataResolved{
		Users:   map[string]*discordgo.User{"u": user},
		Members: map[string]*discordgo.Member{"u": partial},
	}
	cmd := &DiscordApplicationCommand{
		DiscordInteraction: &DiscordInteraction{Interaction: &discordgo.Interaction{GuildID: "g"}},
		Data: discordgo.ApplicationCommandInteractionData{
			Resolved: resolved,
			Options: []*discordgo.ApplicationCommandInteractionDataOption{
				{
					Name:  "target",
					Type:  discordgo.ApplicationCommandOptionUser,
					Value: "u",
				},
			},
		},
	}
	member, err := cmd.OptionMember("target")
	require.NoError(t, err)
	require.Equal(t, "g", member.GuildID)
	require.Equal(t, "nick", member.Nick)
	require.Same(t, user, member.User)
	require.Equal(t, partial.Roles, member.Roles)
	require.Nil(t, partial.User)
	require.Empty(t, partial.GuildID)
	_, err = cmd.OptionMember("absent")
	require.Error(t, err)
	resolved.Members = nil
	_, err = cmd.OptionMember("target")
	require.Error(t, err)
	cmd.Data.Resolved = nil
	_, err = cmd.OptionMember("target")
	require.Error(t, err)
}
