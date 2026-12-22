package customrole

import (
	"fmt"
	"strings"
	"time"

	"github.com/bwmarrin/discordgo"
	"github.com/intrntsrfr/meido/internal/database"
	iutils "github.com/intrntsrfr/meido/internal/utils"
	"github.com/intrntsrfr/meido/pkg/mio"
	"github.com/intrntsrfr/meido/pkg/mio/bot"
	"github.com/intrntsrfr/meido/pkg/mio/discord"
	"github.com/intrntsrfr/meido/pkg/utils/builders"

	"go.uber.org/zap"
)

type module struct {
	*bot.ModuleBase
	db ICustomRoleDB
}

func New(b *bot.Bot, db database.DB, logger mio.Logger) bot.Module {
	logger = logger.Named("CustomRole")
	return &module{
		ModuleBase: bot.NewModule(b, "CustomRole", logger),
		db:         &CustomRoleDB{db},
	}
}

func (m *module) Hook() error {
	m.Bot.Discord.Sess.AddHandlerOnce(func(s *discordgo.Session, r *discordgo.Ready) {
		go clearDeletedRoles(m)
	})

	if err := m.RegisterApplicationCommands(
		myRoleSlash(m),
		customRoleSlash(m)); err != nil {
		return err
	}
	return m.RegisterCommands(
		newSetCustomRoleCommand(m),
		newRemoveCustomRoleCommand(m),
		newMyRoleCommand(m),
		newListCustomRolesCommand(m),
	)
}

func clearDeletedRoles(m *module) {
	refreshTicker := time.NewTicker(time.Hour)
	for range refreshTicker.C {
		m.Logger.Info("Checking for deleted roles")
		for _, g := range m.Bot.Discord.Guilds() {
			if g.Unavailable {
				continue
			}
			roles, err := m.db.GetCustomRolesByGuild(g.ID)
			if err != nil {
				continue
			}
			for _, ur := range roles {
				hasRole := false
				for _, gr := range g.Roles {
					if gr.ID == ur.RoleID {
						hasRole = true
						break
					}
				}
				if hasRole {
					continue
				}
				// delete role from guild if it no longer exists
				if err := m.db.DeleteCustomRole(ur.UID); err != nil {
					m.Logger.Error("Delete custom role failed",
						zap.Int("member roleID", ur.UID),
						zap.String("guildID", ur.GuildID),
						zap.String("roleID", ur.RoleID),
						zap.String("userID", ur.UserID))
				}
			}
		}
	}
}

func newSetCustomRoleCommand(m *module) *bot.ModuleCommand {
	return &bot.ModuleCommand{
		Mod:              m,
		Name:             "setcustomrole",
		Description:      "Sets or changes a custom role for a user",
		Triggers:         []string{"m?setuserrole", "m?setcustomrole"},
		Usage:            "m?setcustomrole [userID] [role]",
		Cooldown:         time.Second * 3,
		CooldownScope:    bot.CooldownScopeChannel,
		RequiredPerms:    discordgo.PermissionManageRoles,
		CheckBotPerms:    false,
		RequiresUserType: bot.UserTypeAny,
		AllowedTypes:     discord.MessageTypeCreate,
		AllowDMs:         false,
		Enabled:          true,
		Execute: func(msg *discord.DiscordMessage) {
			if len(msg.Args()) < 3 {
				return
			}
			targetMember, err := msg.GetMemberAtArg(1)
			if err != nil {
				_, _ = msg.Reply("Could not find that user")
				return
			}

			if targetMember.User.Bot {
				_, _ = msg.Reply("Bots dont get to join the fun")
				return
			}

			g, err := msg.Discord.Guild(msg.Message.GuildID)
			if err != nil {
				_, _ = msg.Reply(err.Error())
				return
			}

			var selectedRole *discordgo.Role
			for _, role := range g.Roles {
				if role.ID == msg.Args()[2] {
					selectedRole = role
				} else if strings.EqualFold(role.Name, strings.Join(msg.Args()[2:], " ")) {
					selectedRole = role
				}
			}

			if selectedRole == nil {
				_, _ = msg.Reply("Could not find that role")
				return
			}

			if err := m.bind(msg.GuildID(), targetMember.User, selectedRole); err != nil {
				m.roleError(msg, err)
				return
			}
			_, _ = msg.Reply(fmt.Sprintf("Set custom role for **%v** to **%v**", targetMember.User, selectedRole.Name))
		},
	}
}

func newRemoveCustomRoleCommand(m *module) *bot.ModuleCommand {
	return &bot.ModuleCommand{
		Mod:              m,
		Name:             "removecustomrole",
		Description:      "Removes a custom role that is bound to a user",
		Triggers:         []string{"m?removeuserrole", "m?removecustomrole"},
		Usage:            "m?removecustomrole [userID]",
		Cooldown:         time.Second * 3,
		CooldownScope:    bot.CooldownScopeChannel,
		RequiredPerms:    discordgo.PermissionManageRoles,
		CheckBotPerms:    false,
		RequiresUserType: bot.UserTypeAny,
		AllowedTypes:     discord.MessageTypeCreate,
		AllowDMs:         false,
		Enabled:          true,
		Execute: func(msg *discord.DiscordMessage) {
			if len(msg.Args()) < 2 {
				return
			}
			targetUser, err := msg.GetMemberOrUserAtArg(1)
			if err != nil {
				_, _ = msg.Reply("Could not find user")
				return
			}

			if targetUser.Bot {
				_, _ = msg.Reply("Bots dont get to join the fun")
				return
			}

			if err := m.unbind(msg.GuildID(), targetUser.ID); err != nil {
				m.roleError(msg, err)
				return
			}
			_, _ = msg.Reply(fmt.Sprintf("Removed custom role from %v", targetUser.Mention()))
		},
	}
}

func newMyRoleCommand(m *module) *bot.ModuleCommand {
	return &bot.ModuleCommand{
		Mod:              m,
		Name:             "myrole",
		Description:      "Displays a users bound role, or lets the user change the name or color of their bound role",
		Triggers:         []string{"m?myrole"},
		Usage:            "m?myrole | m?myrole 123123123123 | m?myrole color c0ffee | m?myrole name jeff",
		Cooldown:         time.Second * 3,
		CooldownScope:    bot.CooldownScopeChannel,
		RequiredPerms:    0,
		CheckBotPerms:    false,
		RequiresUserType: bot.UserTypeAny,
		AllowedTypes:     discord.MessageTypeCreate,
		AllowDMs:         false,
		Enabled:          true,
		Execute:          m.myroleCommand,
	}
}

func (m *module) myroleCommand(msg *discord.DiscordMessage) {
	action, value := "view", ""
	var target *discordgo.User
	switch len(msg.Args()) {
	case 1:
	case 2:
		member, err := msg.GetMemberAtArg(1)
		if err != nil {
			_, _ = msg.Reply("Could not find that user")
			return
		}
		target = member.User
	default:
		action = msg.Args()[1]
		if action != "name" && action != "color" {
			return
		}
		if ok, err := msg.BotHasPermissions(discordgo.PermissionManageRoles); err != nil || !ok {
			_, _ = msg.Reply("I need Manage Roles permission.")
			return
		}
		value = strings.Join(msg.RawArgs()[2:], " ")
	}
	embed, err := m.myRole(msg.GuildID(), msg.Author(), target, action, value)
	if err != nil {
		m.roleError(msg, err)
		return
	}
	_, _ = msg.ReplyEmbed(iutils.PrefixNotice(embed, "myrole "+action))
}

func newListCustomRolesCommand(m *module) *bot.ModuleCommand {
	return &bot.ModuleCommand{
		Mod:              m,
		Name:             "listcustomroles",
		Description:      "Returns a list of custom roles for the server. It also shows whether users with custom roles are in the server or not",
		Triggers:         []string{"m?listuserroles", "m?listcustomroles"},
		Usage:            "m?listcustomroles",
		Cooldown:         time.Second * 30,
		CooldownScope:    bot.CooldownScopeChannel,
		RequiredPerms:    discordgo.PermissionManageRoles,
		CheckBotPerms:    false,
		RequiresUserType: bot.UserTypeAny,
		AllowedTypes:     discord.MessageTypeCreate,
		AllowDMs:         false,
		Enabled:          true,
		Execute: func(msg *discord.DiscordMessage) {
			report, err := m.roleReport(msg.GuildID())
			if err != nil {
				m.roleError(msg, err)
				return
			}
			_, _ = msg.ReplyComplex(builders.NewMessageSendBuilder().AddTextFile("roles.txt", report).
				Build())
		},
	}
}
