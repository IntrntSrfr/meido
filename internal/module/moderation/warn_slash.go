package moderation

import (
	"fmt"
	"strings"
	"time"

	"github.com/bwmarrin/discordgo"
	iutils "github.com/intrntsrfr/meido/internal/utils"
	"github.com/intrntsrfr/meido/pkg/mio/bot"
	"github.com/intrntsrfr/meido/pkg/mio/discord"
	"github.com/intrntsrfr/meido/pkg/utils/builders"
)

func newWarnSlash(m *module) *bot.ModuleApplicationCommand {
	add := bot.Subcommand("add", "Issue a warning").
		AddOption(userOption(true)).
		AddOption(reasonOption(true)).
		Handle(m.addWarning)

	remove := bot.Subcommand("remove", "Choose a warning to remove").
		AddOption(userOption(true)).
		Handle(m.warningMenu)

	clear := bot.Subcommand("clear", "Clear all active warnings after confirmation").
		AddOption(userOption(true)).
		Handle(m.warningMenu)

	one := float64(1)
	log := bot.Subcommand("log", "View a user's warning history").
		AddOption(userOption(true)).
		AddOption(&discordgo.ApplicationCommandOption{
			Name:        "page",
			Description: "Page number, starting at 1",
			Type:        discordgo.ApplicationCommandOptionInteger,
			MinValue:    &one,
		}).
		Handle(m.warningLog)

	count := bot.Subcommand("count", "Count active warnings for yourself or another user").
		AddOption(userOption(false)).
		Handle(m.warningCount)

	zero := float64(0)
	settings := bot.Subcommand("settings", "View or update warning settings").
		AddOption(&discordgo.ApplicationCommandOption{
			Name:        "enabled",
			Description: "Enable warnings",
			Type:        discordgo.ApplicationCommandOptionBoolean,
		}).
		AddOption(&discordgo.ApplicationCommandOption{
			Name:        "max",
			Description: "Number of warnings that triggers a ban",
			Type:        discordgo.ApplicationCommandOptionInteger,
			MinValue:    &one,
			MaxValue:    10,
		}).
		AddOption(&discordgo.ApplicationCommandOption{
			Name:        "days",
			Description: "Days before warnings expire, or 0 for no expiry",
			Type:        discordgo.ApplicationCommandOptionInteger,
			MinValue:    &zero,
			MaxValue:    365,
		}).
		Handle(m.warningSettings)

	return bot.NewSlashCommand(m, "warn").
		Description("Manage member warnings").
		GuildOnly().
		Cooldown(2*time.Second, bot.CooldownScopeChannel).
		AddSubcommand(add).
		AddSubcommand(remove).
		AddSubcommand(clear).
		AddSubcommand(log).
		AddSubcommand(count).
		AddSubcommand(settings).
		Build()
}

// Each subcommand has its own permissions. Anyone can check their count.
func requireWarningPermission(it *discord.DiscordApplicationCommand, permission int64) error {
	actor := it.Interaction.Member
	if actor == nil || actor.Permissions&(permission|discordgo.PermissionAdministrator) == 0 {
		return bot.UserError("You don't have permission to do that.")
	}
	return nil
}

func (m *module) addWarning(it *discord.DiscordApplicationCommand) error {
	if err := requireWarningPermission(it, discordgo.PermissionBanMembers); err != nil {
		return err
	}
	if it.Interaction.AppPermissions&(discordgo.PermissionBanMembers|discordgo.PermissionAdministrator) == 0 {
		return bot.UserError("I need Ban Members permission.")
	}

	reason, err := it.OptionString("reason")
	if err != nil || strings.TrimSpace(reason) == "" {
		return bot.UserError("Enter a reason.")
	}
	if err := it.Defer(); err != nil {
		return err
	}

	target, err := actionTarget(it)
	if err != nil {
		return err
	}

	text, err := m.issueWarning(it.GuildID(), it.AuthorID(), target, reason)
	if err != nil {
		return err
	}
	return it.EditResponse(text)
}

func (m *module) issueWarning(guildID, authorID string, target *discordgo.Member, reason string) (string, error) {
	settings, err := m.db.GetGuild(guildID)
	if err != nil {
		return "", err
	}
	if !settings.UseWarns {
		return "", bot.UserError("Warnings are not enabled.")
	}

	d := m.Bot.Discord
	guild, err := d.Guild(guildID)
	if err != nil {
		return "", err
	}

	userID := target.User.ID
	warnings, err := m.db.GetMemberWarnsIfActive(guildID, userID)
	if err != nil {
		return "", err
	}
	if err := m.db.CreateMemberWarn(guildID, userID, reason, authorID); err != nil {
		return "", err
	}

	count := len(warnings) + 1
	limit := settings.MaxWarns
	channel, dmErr := d.Sess.UserChannelCreate(userID)
	if count < limit {
		if dmErr == nil {
			text := fmt.Sprintf("You were warned in %s for %s. You have %d/%d warnings.",
				guild.Name, reason, count, limit)
			_, _ = d.Sess.ChannelMessageSend(channel.ID, text)
		}
		return fmt.Sprintf("%s has been warned. They have %d/%d warnings.", target.User, count, limit), nil
	}

	if dmErr == nil {
		text := fmt.Sprintf("You have been banned from %s for reaching %d warnings. Last warning: %s",
			guild.Name, limit, reason)
		_, _ = d.Sess.ChannelMessageSend(channel.ID, text)
	}

	audit := fmt.Sprintf("Acquired %d warnings.", count)
	if err := d.Sess.GuildBanCreateWithReason(guildID, userID, audit, 0); err != nil {
		return "", bot.UserError("The warning was saved, but I couldn't ban the user.")
	}

	if err := m.db.ClearActiveUserWarns(guildID, userID, d.BotUser().ID); err != nil {
		return "", bot.UserError("The ban succeeded, but I couldn't clear the warnings.")
	}
	return fmt.Sprintf("%s was banned after %d warnings.", target.User, count), nil
}

func (m *module) warningCount(it *discord.DiscordApplicationCommand) error {
	target := it.Interaction.Member.User
	if it.HasOption("user") {
		user, err := it.OptionUser("user")
		if err != nil {
			return err
		}
		target = user
	}

	if err := it.DeferEphemeral(); err != nil {
		return err
	}
	settings, err := m.db.GetGuild(it.GuildID())
	if err != nil {
		return err
	}
	if !settings.UseWarns {
		return bot.UserError("Warnings are not enabled.")
	}

	warnings, err := m.db.GetMemberWarnsIfActive(it.GuildID(), target.ID)
	if err != nil {
		return err
	}

	return it.EditResponse(fmt.Sprintf("%s has %d/%d warnings.", target, len(warnings), settings.MaxWarns))
}

func (m *module) warningLog(it *discord.DiscordApplicationCommand) error {
	if err := requireWarningPermission(it, discordgo.PermissionManageMessages); err != nil {
		return err
	}

	target, err := it.OptionUser("user")
	if err != nil {
		return err
	}
	page := int64(1)
	if it.HasOption("page") {
		page, err = it.OptionInt("page")
		if err != nil || page < 1 {
			return bot.UserError("Invalid page.")
		}
	}

	if err := it.DeferEphemeral(); err != nil {
		return err
	}
	warnings, err := m.db.GetMemberWarns(it.GuildID(), target.ID)
	if err != nil {
		return err
	}

	const size = 10
	pages := max(1, (len(warnings)+size-1)/size)
	if page > int64(pages) {
		return bot.UserError("Page does not exist.")
	}

	embed := builders.NewEmbedBuilder().
		WithTitle(fmt.Sprintf("Warnings issued to %s", target)).
		WithOkColor().
		WithFooter(fmt.Sprintf("Page %d of %d", page, pages), "")

	if len(warnings) == 0 {
		embed.WithDescription("No warnings.")
	}

	start := (int(page) - 1) * size
	for _, warning := range warnings[start:min(start+size, len(warnings))] {
		title := fmt.Sprintf("#%d · Issued by %s", warning.UID, warning.GivenByID)
		if !warning.IsValid {
			title += " · Cleared"
			if warning.ClearedByID != nil {
				title += " by " + *warning.ClearedByID
			}
		}
		value := fmt.Sprintf("<t:%d:R> · %s", warning.GivenAt.Unix(), warning.Reason)
		embed.AddField(title, value, false)
	}

	return iutils.EditEmbed(it, embed.Build())
}

func (m *module) warningSettings(it *discord.DiscordApplicationCommand) error {
	if err := requireWarningPermission(it, discordgo.PermissionAdministrator); err != nil {
		return err
	}
	if err := it.DeferEphemeral(); err != nil {
		return err
	}

	settings, err := m.db.GetGuild(it.GuildID())
	if err != nil {
		return err
	}

	if it.HasOption("enabled") {
		settings.UseWarns, err = it.OptionBool("enabled")
		if err != nil {
			return err
		}
	}
	if it.HasOption("max") {
		limit, err := it.OptionInt("max")
		if err != nil || limit < 1 || limit > 10 {
			return bot.UserError("The warning limit must be between 1 and 10.")
		}
		settings.MaxWarns = int(limit)
	}
	if it.HasOption("days") {
		days, err := it.OptionInt("days")
		if err != nil || days < 0 || days > 365 {
			return bot.UserError("Choose between 0 and 365 days.")
		}
		settings.WarnDuration = int(days)
	}

	if it.HasOption("enabled") || it.HasOption("max") || it.HasOption("days") {
		if err := m.db.UpdateGuild(settings); err != nil {
			return err
		}
	}

	expiry := "Never"
	if settings.WarnDuration > 0 {
		expiry = fmt.Sprintf("%d days", settings.WarnDuration)
	}
	embed := builders.NewEmbedBuilder().
		WithTitle("Warning settings").
		WithOkColor().
		AddField("Warnings", warnsEnabledText[settings.UseWarns], true).
		AddField("Ban threshold", fmt.Sprint(settings.MaxWarns), true).
		AddField("Expiry", expiry, true)

	return iutils.EditEmbed(it, embed.Build())
}
