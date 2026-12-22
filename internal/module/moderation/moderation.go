package moderation

import (
	"strconv"
	"strings"
	"time"

	"github.com/bwmarrin/discordgo"
	"github.com/intrntsrfr/meido/internal/database"
	"github.com/intrntsrfr/meido/pkg/mio"
	"github.com/intrntsrfr/meido/pkg/mio/bot"
	"github.com/intrntsrfr/meido/pkg/mio/discord"
	"go.uber.org/zap"
)

type module struct {
	*bot.ModuleBase
	db IModerationDB
}

func New(b *bot.Bot, db database.DB, logger mio.Logger) bot.Module {
	logger = logger.Named("Moderation")
	return &module{
		ModuleBase: bot.NewModule(b, "Moderation", logger),
		db:         &ModerationDB{DB: db, IWarnDB: &WarnDB{db}},
	}
}

func (m *module) Hook() error {
	m.Bot.Discord.AddEventHandlerOnce(checkWarnInterval(m))

	if err := m.RegisterApplicationCommands(
		banSlash(m),
		unbanSlash(m),
		hackbanSlash(m),
		newKickSlash(m),
		newWarnSlash(m),
		newTimeoutSlash(m, "mute"),
		newTimeoutSlash(m, "unmute"),
	); err != nil {
		return err
	}

	if err := m.Component("warn:{action}:{owner}:{target}:{latest}:{expires}").
		GuildOnly().
		RequireAuthor("owner").
		RequireUserPermissions(discordgo.PermissionBanMembers).
		Handle(m.handleWarningMenu); err != nil {
		return err
	}

	return m.RegisterCommands(
		newBanCommand(m),
		newUnbanCommand(m),
		newHackbanCommand(m),
		newKickCommand(m),
		newWarnCommand(m),
		newClearWarnCommand(m),
		newWarnLogCommand(m),
		newClearAllWarnsCommand(m),
		newWarnCountCommand(m),
		newModerationSettingsCommand(m),
		newMuteCommand(m),
		newUnmuteCommand(m),
	)
}

func checkWarnInterval(m *module) func(s *discordgo.Session, r *discordgo.Ready) {
	return func(s *discordgo.Session, r *discordgo.Ready) {
		refreshTicker := time.NewTicker(time.Hour)
		go func() {
			for range refreshTicker.C {
				m.Logger.Info("Checking for expired warns")
				for _, g := range m.Bot.Discord.Guilds() {
					if g.Unavailable {
						continue
					}
					gc, err := m.db.GetGuild(g.ID)
					if err != nil || gc.WarnDuration <= 0 {
						continue
					}

					warns, err := m.db.GetGuildWarnsIfActive(g.ID)
					if err != nil {
						continue
					}

					dur := time.Duration(gc.WarnDuration) * 24 * time.Hour
					for _, warn := range warns {
						if time.Since(warn.GivenAt) > dur {
							t := time.Now()
							warn.IsValid = false
							warn.ClearedByID = &m.Bot.Discord.Sess.State().User.ID
							warn.ClearedAt = &t
							if err := m.db.UpdateMemberWarn(warn); err != nil {
								m.Logger.Error("Updating warn failed", zap.Error(err), zap.Int("warn UID", warn.UID))
							}
						}
					}
				}
			}
		}()
	}
}

func newBanCommand(m *module) *bot.ModuleCommand {
	return &bot.ModuleCommand{
		Mod:              m,
		Name:             "ban",
		Description:      "Bans a user. Days of messages to be deleted and reason is optional",
		Triggers:         []string{"m?ban", "m?b", ".b", ".ban"},
		Usage:            ".b [user] <days> <reason>",
		Cooldown:         time.Second * 2,
		CooldownScope:    bot.CooldownScopeChannel,
		RequiredPerms:    discordgo.PermissionBanMembers,
		CheckBotPerms:    true,
		RequiresUserType: bot.UserTypeAny,
		AllowedTypes:     discord.MessageTypeCreate,
		AllowDMs:         false,
		Enabled:          true,
		Execute:          m.banCommand,
	}
}

func (m *module) banCommand(msg *discord.DiscordMessage) {
	if len(msg.Args()) < 2 {
		return
	}

	reason := ""
	pruneDays := 0

	targetUser, err := msg.GetUserAtArg(1)
	if err != nil {
		_, _ = msg.Reply("Could not find that user!")
		return
	}

	if targetUser.ID == msg.Sess.State().User.ID {
		_, _ = msg.Reply("no (i can not ban myself)")
		return
	}
	if targetUser.ID == msg.AuthorID() {
		_, _ = msg.Reply("no (you can not ban yourself)")
		return
	}

	if len(msg.Args()) > 2 {
		reason = strings.Join(msg.RawArgs()[2:], " ")
		pruneDays, err = strconv.Atoi(msg.Args()[2])
		if err == nil {
			reason = strings.Join(msg.RawArgs()[3:], " ")
			if pruneDays > 7 {
				pruneDays = 7
			} else if pruneDays < 0 {
				pruneDays = 0
			}
		}
	}

	embed, err := m.ban(msg.Discord, msg.GuildID(), msg.Author(), msg.Member(), targetUser, reason, pruneDays)
	if err != nil {
		_, _ = msg.Reply(err.Error())
		return
	}
	_, _ = msg.ReplyEmbed(embed)
}

func newUnbanCommand(m *module) *bot.ModuleCommand {
	return &bot.ModuleCommand{
		Mod:              m,
		Name:             "unban",
		Description:      "Unbans a user",
		Triggers:         []string{"m?unban", "m?ub", ".ub", ".unban"},
		Usage:            ".unban [userID]",
		Cooldown:         time.Second * 2,
		CooldownScope:    bot.CooldownScopeChannel,
		RequiredPerms:    discordgo.PermissionBanMembers,
		CheckBotPerms:    true,
		RequiresUserType: bot.UserTypeAny,
		AllowedTypes:     discord.MessageTypeCreate,
		AllowDMs:         false,
		Enabled:          true,
		Execute:          m.unbanCommand,
	}
}

func (m *module) unbanCommand(msg *discord.DiscordMessage) {
	if len(msg.Args()) < 2 {
		return
	}

	embed, err := unban(msg.Discord, msg.GuildID(), msg.Args()[1])
	if err != nil {
		_, _ = msg.Reply(err.Error())
		return
	}
	_, _ = msg.ReplyEmbed(embed)
}

func newHackbanCommand(m *module) *bot.ModuleCommand {
	return &bot.ModuleCommand{
		Mod:              m,
		Name:             "hackban",
		Description:      "Hackbans one or several users. Prunes 7 days. Only accepts user IDs.",
		Triggers:         []string{"m?hackban", "m?hb"},
		Usage:            "m?hb [userID] <additional userIDs...>",
		Cooldown:         time.Second * 3,
		CooldownScope:    bot.CooldownScopeChannel,
		RequiredPerms:    discordgo.PermissionBanMembers,
		CheckBotPerms:    true,
		RequiresUserType: bot.UserTypeAny,
		AllowedTypes:     discord.MessageTypeCreate,
		AllowDMs:         false,
		Enabled:          true,
		Execute: func(msg *discord.DiscordMessage) {
			if len(msg.Args()) < 2 {
				return
			}

			_, _ = msg.Reply(massBan(msg.Discord, msg.GuildID(), msg.Author(), msg.Member(), msg.Args()[1:]))
		},
	}
}

func newKickCommand(m *module) *bot.ModuleCommand {
	return &bot.ModuleCommand{
		Mod:              m,
		Name:             "kick",
		Description:      "Kicks a user. Reason is optional",
		Triggers:         []string{"m?kick", "m?k", ".kick", ".k"},
		Usage:            "m?k [user] <reason>",
		Cooldown:         time.Second * 2,
		CooldownScope:    bot.CooldownScopeChannel,
		RequiredPerms:    discordgo.PermissionKickMembers,
		CheckBotPerms:    true,
		RequiresUserType: bot.UserTypeAny,
		AllowedTypes:     discord.MessageTypeCreate,
		AllowDMs:         false,
		Enabled:          true,
		Execute:          m.kickCommand,
	}
}

func (m *module) kickCommand(msg *discord.DiscordMessage) {
	if len(msg.Args()) < 2 {
		return
	}

	targetUser, err := msg.GetMemberAtArg(1)
	if err != nil {
		_, _ = msg.Reply("Could not find that user!")
		return
	}

	if targetUser.User.ID == msg.Sess.State().User.ID {
		_, _ = msg.Reply("no (I can not kick myself)")
		return
	}

	if targetUser.User.ID == msg.AuthorID() {
		_, _ = msg.Reply("no (you can not kick yourself)")
		return
	}

	reason := ""
	if len(msg.Args()) > 2 {
		reason = strings.Join(msg.RawArgs()[2:], " ")
	}

	if !msg.TargetRoleIsLowest(targetUser) {
		_, _ = msg.Reply("no (you can only kick users who are below you and me in the role hierarchy)")
		return
	}

	embed, err := kick(msg.Discord, msg.GuildID(), msg.Author(), targetUser, reason)
	if err != nil {
		_, _ = msg.Reply(err.Error())
		return
	}
	_, _ = msg.ReplyEmbed(embed)
}
