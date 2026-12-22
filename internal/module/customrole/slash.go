package customrole

import (
	"fmt"
	"strings"
	"time"

	"github.com/bwmarrin/discordgo"
	iutils "github.com/intrntsrfr/meido/internal/utils"
	"github.com/intrntsrfr/meido/pkg/mio/bot"
	"github.com/intrntsrfr/meido/pkg/mio/discord"
)

func myRoleSlash(m *module) *bot.ModuleApplicationCommand {
	cmd := bot.NewSlashCommand(m, "myrole").
		GuildOnly().
		Description("View or customize a bound role").
		Cooldown(3*time.Second, bot.CooldownScopeChannel)

	view := bot.Subcommand("view", "View a custom role").
		AddOption(&discordgo.ApplicationCommandOption{
			Name:        "user",
			Description: "Member (defaults to you)",
			Type:        discordgo.ApplicationCommandOptionUser,
		}).
		Handle(m.myRoleHandler("view"))

	name := bot.Subcommand("name", "Rename your custom role").
		AddOption(&discordgo.ApplicationCommandOption{
			Name:        "name",
			Description: "New role name",
			Type:        discordgo.ApplicationCommandOptionString,
			Required:    true,
			MaxLength:   100,
		}).
		Handle(m.myRoleHandler("name"))

	color := bot.Subcommand("color", "Change your custom role color").
		AddOption(&discordgo.ApplicationCommandOption{
			Name:        "hex",
			Description: "Hex color, e.g. #C0FFEE",
			Type:        discordgo.ApplicationCommandOptionString,
			Required:    true,
			MaxLength:   7,
		}).
		Handle(m.myRoleHandler("color"))

	return cmd.AddSubcommand(view).
		AddSubcommand(name).
		AddSubcommand(color).
		Build()
}

func (m *module) myRoleHandler(action string) bot.ApplicationHandler {
	return func(it *discord.DiscordApplicationCommand) error {
		var target *discordgo.User
		var value string
		var err error

		if action == "view" {
			if it.HasOption("user") {
				member, err := it.OptionMember("user")
				if err != nil {
					return bot.UserError("Choose a server member.")
				}

				target = member.User
			}
		} else {
			if it.Interaction.AppPermissions&(discordgo.PermissionManageRoles|discordgo.PermissionAdministrator) == 0 {
				return bot.UserError("I need Manage Roles permission.")
			}

			option := "name"
			if action == "color" {
				option = "hex"
			}

			value, err = it.OptionString(option)
			if err != nil {
				return err
			}
		}

		if err := it.Defer(); err != nil {
			return err
		}

		embed, err := m.myRole(it.GuildID(), it.Interaction.Member.User, target, action, value)
		if err != nil {
			return err
		}

		return iutils.EditEmbed(it, embed)
	}
}

func customRoleSlash(m *module) *bot.ModuleApplicationCommand {
	user := &discordgo.ApplicationCommandOption{
		Name:        "user",
		Description: "User whose binding to change",
		Type:        discordgo.ApplicationCommandOptionUser,
		Required:    true,
	}

	set := bot.Subcommand("set", "Bind a role to a member").
		AddOption(user).
		AddOption(&discordgo.ApplicationCommandOption{
			Name:        "role",
			Description: "Role to bind",
			Type:        discordgo.ApplicationCommandOptionRole,
			Required:    true,
		}).
		Handle(m.setRole)

	remove := bot.Subcommand("remove", "Remove a user's binding").
		AddOption(user).
		Handle(m.removeRole)

	list := bot.Subcommand("list", "Download this server's role bindings").
		Handle(m.listRoles)

	return bot.NewSlashCommand(m, "customrole").
		GuildOnly().
		Description("Manage custom role bindings").
		DefaultMemberPermissions(discordgo.PermissionManageRoles).
		RequireUserPermissions(discordgo.PermissionManageRoles).
		Cooldown(3*time.Second, bot.CooldownScopeChannel).
		AddSubcommand(set).
		AddSubcommand(remove).
		AddSubcommand(list).
		Build()
}

func (m *module) setRole(it *discord.DiscordApplicationCommand) error {
	member, err := it.OptionMember("user")
	if err != nil {
		return bot.UserError("Choose a server member.")
	}

	role, err := it.OptionRole("role")
	if err != nil {
		return err
	}

	if err := it.DeferEphemeral(); err != nil {
		return err
	}

	if err := m.bind(it.GuildID(), member.User, role); err != nil {
		return err
	}

	return it.EditResponse(fmt.Sprintf("Bound %s to %s.", role.Mention(), member.User.Mention()))
}

func (m *module) removeRole(it *discord.DiscordApplicationCommand) error {
	target, err := it.OptionUser("user")
	if err != nil {
		return err
	}

	if err := it.DeferEphemeral(); err != nil {
		return err
	}

	if err := m.unbind(it.GuildID(), target.ID); err != nil {
		return err
	}

	return it.EditResponse("Removed the custom role binding for " + target.Mention() + ".")
}

func (m *module) listRoles(it *discord.DiscordApplicationCommand) error {
	if err := it.DeferEphemeral(); err != nil {
		return err
	}
	// The report can require one member lookup per binding.
	if _, ok := m.Bot.Cooldowns.TryAcquire("customrole:list:"+it.ChannelID(), 30*time.Second); !ok {
		return bot.UserError("Please wait 30 seconds between reports.")
	}

	report, err := m.roleReport(it.GuildID())
	if err != nil {
		return err
	}

	_, err = it.EditResponseComplex(&discordgo.WebhookEdit{
		Files: []*discordgo.File{{Name: "roles.txt", Reader: strings.NewReader(report)}},
	})
	return err
}
