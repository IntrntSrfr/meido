package moderation

import (
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/bwmarrin/discordgo"
	"github.com/dustin/go-humanize"
	"github.com/intrntsrfr/meido/pkg/mio/bot"
	"github.com/intrntsrfr/meido/pkg/mio/discord"
	"github.com/intrntsrfr/meido/pkg/utils/builders"
)

func newWarnCommand(m *module) *bot.ModuleCommand {
	return &bot.ModuleCommand{
		Mod:              m,
		Name:             "warn",
		Description:      "Warns a user. Requires warnings enabled.",
		Triggers:         []string{"m?warn", ".warn"},
		Usage:            "m?warn [user] <reason>",
		Cooldown:         time.Second * 2,
		CooldownScope:    bot.CooldownScopeChannel,
		RequiredPerms:    discordgo.PermissionBanMembers,
		CheckBotPerms:    true,
		RequiresUserType: bot.UserTypeAny,
		AllowedTypes:     discord.MessageTypeCreate,
		AllowDMs:         false,
		Enabled:          true,
		Execute:          m.warnCommand,
	}
}

func (m *module) warnCommand(msg *discord.DiscordMessage) {
	if len(msg.Args()) < 2 {
		return
	}

	reason := "No reason"
	targetMember, err := msg.GetMemberAtArg(1)
	if err != nil {
		_, _ = msg.Reply("Could not find that user!")
		return
	}

	if targetMember.User.ID == msg.Discord.BotUser().ID {
		_, _ = msg.Reply("no (I will not warn myself)")
		return
	}
	if targetMember.User.ID == msg.AuthorID() {
		_, _ = msg.Reply("no (you can not warn yourself)")
		return
	}

	if !msg.TargetRoleIsLowest(targetMember) {
		_, _ = msg.Reply("no (you can only warn users who are below you and me in the role hierarchy)")
		return
	}

	if len(msg.Args()) > 2 {
		reason = strings.Join(msg.RawArgs()[2:], " ")
	}

	text, err := m.issueWarning(msg.GuildID(), msg.AuthorID(), targetMember, reason)
	if err != nil {
		m.warningError(msg, err)
		return
	}
	_, _ = msg.Reply(text)
}

func (m *module) warningError(msg *discord.DiscordMessage, err error) {
	if userErr, ok := err.(bot.UserError); ok {
		_, _ = msg.Reply(userErr.Error())
		return
	}

	m.Logger.Error("Warning operation failed", "error", err)
	_, _ = msg.Reply("There was an issue, please try again!")
}

func newWarnLogCommand(m *module) *bot.ModuleCommand {
	return &bot.ModuleCommand{
		Mod:              m,
		Name:             "warnlog",
		Description:      "Displays a users warns",
		Triggers:         []string{"m?warnlog"},
		Usage:            "m?warnlog [user] <page>",
		Cooldown:         time.Second * 5,
		CooldownScope:    bot.CooldownScopeChannel,
		RequiredPerms:    discordgo.PermissionManageMessages,
		CheckBotPerms:    false,
		RequiresUserType: bot.UserTypeAny,
		AllowedTypes:     discord.MessageTypeCreate,
		AllowDMs:         false,
		Enabled:          true,
		Execute:          m.warnlogCommand,
	}
}

func (m *module) warnlogCommand(msg *discord.DiscordMessage) {
	if len(msg.Args()) < 2 {
		return
	}
	page := 0
	var err error
	if len(msg.Args()) > 2 {
		page, err = strconv.Atoi(msg.Args()[2])
		if err != nil || page < 1 {
			_, _ = msg.Reply("Invalid page")
			return
		}
		page--
	}

	targetUser, err := msg.GetMemberOrUserAtArg(1)
	if err != nil {
		_, _ = msg.Reply("Could not find that user!")
		return
	}

	warns, err := m.db.GetMemberWarns(msg.GuildID(), targetUser.ID)
	if err != nil {
		_, _ = msg.Reply("There was an issue, please try again!")
		return
	}

	embed := builders.NewEmbedBuilder().
		WithTitle(fmt.Sprintf("Warnings issued to %v", targetUser.String())).
		WithOkColor().
		WithFooter(fmt.Sprintf("Page %v", page+1), "")

	if len(warns) <= 0 {
		embed.WithDescription("No warns")
		_, _ = msg.ReplyEmbed(embed.Build())
		return
	}
	if page*10 > len(warns) {
		_, _ = msg.Reply("Page does not exist.")
		return
	}

	warns = warns[page*10 : min(page*10+10, len(warns))]
	userCache := make(map[string]*discordgo.User) // to cache users in case someone authored or cleared multiple
	for _, warn := range warns {
		field := &discordgo.MessageEmbedField{}
		field.Value = warn.Reason

		gb, ok := userCache[warn.GivenByID]
		if !ok {
			gb, err = msg.Discord.Sess.User(warn.GivenByID)
			if err != nil {
				_, _ = msg.Reply("There was an issue, please try again!")
				continue
			}
			userCache[warn.GivenByID] = gb
		}

		if warn.IsValid {
			field.Name = fmt.Sprintf("ID: %v | Issued by %v (%v) %v", warn.UID, gb.String(), gb.ID, humanize.Time(warn.GivenAt))
			embed.Fields = append(embed.Fields, field)
			continue
		}
		if warn.ClearedByID == nil {
			continue
		}

		cb, ok := userCache[*warn.ClearedByID]
		if !ok {
			cb, err = msg.Discord.Sess.User(*warn.ClearedByID)
			if err != nil {
				_, _ = msg.Reply("There was an issue, please try again!")
				continue
			}
			userCache[*warn.ClearedByID] = cb
		}
		field.Name = fmt.Sprintf("ID: %v | !CLEARED! | Cleared by %v (%v) %v", warn.UID, cb.String(), cb.ID, humanize.Time(*warn.ClearedAt))
		embed.Fields = append(embed.Fields, field)
	}
	_, _ = msg.ReplyEmbed(embed.Build())
}

func newWarnCountCommand(m *module) *bot.ModuleCommand {
	return &bot.ModuleCommand{
		Mod:              m,
		Name:             "warncount",
		Description:      "Displays how many warns a user has. User can be specified. Message author will be used if no user is provided.",
		Triggers:         []string{"m?warncount"},
		Usage:            "m?warncount <user>",
		Cooldown:         time.Second * 2,
		CooldownScope:    bot.CooldownScopeChannel,
		RequiredPerms:    0,
		CheckBotPerms:    false,
		RequiresUserType: bot.UserTypeAny,
		AllowedTypes:     discord.MessageTypeCreate,
		AllowDMs:         false,
		Enabled:          true,
		Execute:          m.warncountCommand,
	}
}

func (m *module) warncountCommand(msg *discord.DiscordMessage) {
	gc, err := m.db.GetGuild(msg.GuildID())
	if err != nil {
		_, _ = msg.Reply("There was an issue, please try again!")
		return
	}

	if !gc.UseWarns {
		_, _ = msg.Reply("Warnings are not enabled")
		return
	}

	targetUser := msg.Author()
	if len(msg.Args()) > 1 {
		targetUser, err = msg.GetMemberOrUserAtArg(1)
		if err != nil {
			_, _ = msg.Reply("Could not find that user!")
			return
		}
	}
	warns, err := m.db.GetMemberWarnsIfActive(msg.GuildID(), targetUser.ID)
	if err != nil {
		return
	}
	_, _ = msg.Reply(fmt.Sprintf("%v is at %v/%v warns", targetUser.String(), len(warns), gc.MaxWarns))
}

func newClearWarnCommand(m *module) *bot.ModuleCommand {
	return &bot.ModuleCommand{
		Mod:              m,
		Name:             "pardon",
		Description:      "Pardons a user. Opens a menu to clear a warn belonging to them.",
		Triggers:         []string{"m?pardon", "m?clearwarn"},
		Usage:            "m?pardon <user>",
		Cooldown:         time.Second * 3,
		CooldownScope:    bot.CooldownScopeChannel,
		RequiredPerms:    discordgo.PermissionBanMembers,
		CheckBotPerms:    false,
		RequiresUserType: bot.UserTypeAny,
		AllowedTypes:     discord.MessageTypeCreate,
		AllowDMs:         false,
		Enabled:          true,
		Execute:          m.clearwarnCommand,
	}
}

func (m *module) clearwarnCommand(msg *discord.DiscordMessage) {
	if len(msg.Args()) < 2 {
		return
	}

	targetMember, err := msg.GetMemberAtArg(1)
	if err != nil {
		return
	}

	menu, err := m.warningPrompt(msg.GuildID(), msg.AuthorID(), targetMember.User, false)
	if err != nil {
		m.warningError(msg, err)
		return
	}
	_, _ = msg.ReplyComplex(menu)
}

func newClearAllWarnsCommand(m *module) *bot.ModuleCommand {
	return &bot.ModuleCommand{
		Mod:              m,
		Name:             "pardonall",
		Description:      "Pardons all active warns for a member",
		Triggers:         []string{"m?pardonall", "m?clearallwarns"},
		Usage:            "m?pardonall <user>",
		Cooldown:         time.Second * 5,
		CooldownScope:    bot.CooldownScopeChannel,
		RequiredPerms:    discordgo.PermissionBanMembers,
		CheckBotPerms:    false,
		RequiresUserType: bot.UserTypeAny,
		AllowedTypes:     discord.MessageTypeCreate,
		AllowDMs:         false,
		Enabled:          true,
		Execute:          m.clearallwarnsCommand,
	}
}

func (m *module) clearallwarnsCommand(msg *discord.DiscordMessage) {
	if len(msg.Args()) < 2 {
		return
	}

	targetMember, err := msg.GetMemberAtArg(1)
	if err != nil {
		_, _ = msg.Reply("Could not find that member")
		return
	}

	menu, err := m.warningPrompt(msg.GuildID(), msg.AuthorID(), targetMember.User, true)
	if err != nil {
		m.warningError(msg, err)
		return
	}
	_, _ = msg.ReplyComplex(menu)
}
