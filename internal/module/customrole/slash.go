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
	cmd := bot.NewSlashCommand(m, "myrole").GuildOnly().Description("View or customize a bound role").Cooldown(3*time.Second, bot.CooldownScopeChannel)
	for _, action := range []string{"view", "name", "color"} {
		var sub *bot.SubcommandBuilder
		switch action {
		case "view":
			sub = bot.Subcommand(action, "View a custom role").AddOption(&discordgo.ApplicationCommandOption{Name: "user", Description: "Member (defaults to you)", Type: discordgo.ApplicationCommandOptionUser})
		case "name":
			sub = bot.Subcommand(action, "Rename your custom role").AddOption(&discordgo.ApplicationCommandOption{Name: "name", Description: "New role name", Type: discordgo.ApplicationCommandOptionString, Required: true, MaxLength: 100})
		case "color":
			sub = bot.Subcommand(action, "Change your custom role color").AddOption(&discordgo.ApplicationCommandOption{Name: "hex", Description: "Hex color, e.g. #C0FFEE", Type: discordgo.ApplicationCommandOptionString, Required: true, MaxLength: 7})
		}
		cmd.AddSubcommand(sub.Handle(func(it *discord.DiscordApplicationCommand) error {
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
		}))
	}
	return cmd.Build()
}

func customRoleSlash(m *module) *bot.ModuleApplicationCommand {
	user := &discordgo.ApplicationCommandOption{Name: "user", Description: "User whose binding to change", Type: discordgo.ApplicationCommandOptionUser, Required: true}
	return bot.NewSlashCommand(m, "customrole").GuildOnly().Description("Manage custom role bindings").
		DefaultMemberPermissions(discordgo.PermissionManageRoles).RequireUserPermissions(discordgo.PermissionManageRoles).
		Cooldown(3*time.Second, bot.CooldownScopeChannel).
		AddSubcommand(bot.Subcommand("set", "Bind a role to a member").AddOption(user).
			AddOption(&discordgo.ApplicationCommandOption{Name: "role", Description: "Role to bind", Type: discordgo.ApplicationCommandOptionRole, Required: true}).
			Handle(func(it *discord.DiscordApplicationCommand) error {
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
			})).
		AddSubcommand(bot.Subcommand("remove", "Remove a user's binding").AddOption(user).Handle(func(it *discord.DiscordApplicationCommand) error {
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
		})).
		AddSubcommand(bot.Subcommand("list", "Download this server's role bindings").Handle(func(it *discord.DiscordApplicationCommand) error {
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
			_, err = it.EditResponseComplex(&discordgo.WebhookEdit{Files: []*discordgo.File{{Name: "roles.txt", Reader: strings.NewReader(report)}}})
			return err
		})).Build()
}
