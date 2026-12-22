package moderation

import (
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/bwmarrin/discordgo"
	iutils "github.com/intrntsrfr/meido/internal/utils"
	"github.com/intrntsrfr/meido/pkg/mio/bot"
	"github.com/intrntsrfr/meido/pkg/mio/discord"
	"github.com/intrntsrfr/meido/pkg/utils/builders"
)

func banBuilder(m *module, name, description string, delay time.Duration) *bot.ModuleApplicationCommandBuilder {
	return bot.NewSlashCommand(m, name).Description(description).GuildOnly().
		DefaultMemberPermissions(discordgo.PermissionBanMembers).
		RequireUserPermissions(discordgo.PermissionBanMembers).
		RequireBotPermissions(discordgo.PermissionBanMembers).
		Cooldown(delay, bot.CooldownScopeChannel)
}

func banSlash(m *module) *bot.ModuleApplicationCommand {
	zero := float64(0)
	cmd := banBuilder(m, "ban", "Ban a user", 2*time.Second).
		AddOption(&discordgo.ApplicationCommandOption{
			Name:        "user",
			Description: "User to ban",
			Type:        discordgo.ApplicationCommandOptionUser,
			Required:    true,
		}).
		AddOption(&discordgo.ApplicationCommandOption{
			Name:        "days",
			Description: "Days of message history to delete (0–7)",
			Type:        discordgo.ApplicationCommandOptionInteger,
			MinValue:    &zero,
			MaxValue:    7,
		}).
		AddOption(&discordgo.ApplicationCommandOption{
			Name:        "reason",
			Description: "Reason for the ban",
			Type:        discordgo.ApplicationCommandOptionString,
			MaxLength:   400,
		})

	run := func(it *discord.DiscordApplicationCommand) error {
		target, err := it.OptionUser("user")
		if err != nil {
			return bot.UserError("Choose a user.")
		}

		var days int64
		var reason string

		if it.HasOption("days") {
			days, err = it.OptionInt("days")
			if err != nil || days < 0 || days > 7 {
				return bot.UserError("Choose between 0 and 7 days.")
			}
		}

		if it.HasOption("reason") {
			reason, err = it.OptionString("reason")
			if err != nil {
				return err
			}
		}

		if err := it.Defer(); err != nil {
			return err
		}

		actor := it.Interaction.Member
		embed, err := m.ban(it.Discord, it.GuildID(), actor.User, actor, target, reason, int(days))
		if err != nil {
			return err
		}

		return iutils.EditEmbed(it, embed)
	}

	return cmd.Handle(run).Build()
}

func unbanSlash(m *module) *bot.ModuleApplicationCommand {
	cmd := banBuilder(m, "unban", "Unban a user by ID", 2*time.Second).
		AddOption(&discordgo.ApplicationCommandOption{
			Name:        "id",
			Description: "User ID",
			Type:        discordgo.ApplicationCommandOptionString,
			Required:    true,
		})

	run := func(it *discord.DiscordApplicationCommand) error {
		id, err := it.OptionString("id")
		if err != nil {
			return err
		}

		if err := it.Defer(); err != nil {
			return err
		}

		embed, err := unban(it.Discord, it.GuildID(), strings.TrimSpace(id))
		if err != nil {
			return err
		}

		return iutils.EditEmbed(it, embed)
	}

	return cmd.Handle(run).Build()
}

func hackbanSlash(m *module) *bot.ModuleApplicationCommand {
	description := "Mass ban users by ID, including non-members, and delete seven days of messages"
	cmd := banBuilder(m, "hackban", description, 3*time.Second).
		AddOption(&discordgo.ApplicationCommandOption{
			Name:        "ids",
			Description: "Space-separated user IDs",
			Type:        discordgo.ApplicationCommandOptionString,
			Required:    true,
		})

	run := func(it *discord.DiscordApplicationCommand) error {
		ids, err := it.OptionString("ids")
		if err != nil || strings.TrimSpace(ids) == "" {
			return bot.UserError("Enter at least one user ID.")
		}

		if err := it.Defer(); err != nil {
			return err
		}

		actor := it.Interaction.Member
		return it.EditResponse(massBan(it.Discord, it.GuildID(), actor.User, actor, strings.Fields(ids)))
	}

	return cmd.Handle(run).Build()
}

// Only an explicit Unknown Member response allows skipping role comparison.
func banTarget(
	d *discord.Discord,
	gid string,
	author *discordgo.User,
	actor *discordgo.Member,
	id string,
) (*discordgo.Member, error) {
	if id == author.ID || id == d.BotUser().ID {
		return nil, bot.UserError("You can't ban yourself or this bot.")
	}

	member, err := d.FetchMember(gid, id)
	if err != nil {
		var rest *discordgo.RESTError

		if errors.As(err, &rest) && rest.Message != nil && rest.Message.Code == discordgo.ErrCodeUnknownMember {
			return nil, nil
		}

		return nil, bot.UserError("I couldn't verify that user's membership.")
	}

	if !d.TargetRoleIsLowest(gid, actor, member) {
		return nil, bot.UserError("You can only ban users below both you and me in the role hierarchy.")
	}

	return member, nil
}

func massBan(d *discord.Discord, gid string, author *discordgo.User, actor *discordgo.Member, ids []string) string {
	success, failed, invalid := 0, 0, 0
	seen := map[string]bool{}
	for _, id := range ids {
		if !iutils.ValidID(id) {
			invalid++
			continue
		}

		if seen[id] {
			continue
		}

		seen[id] = true
		if _, err := banTarget(d, gid, author, actor, id); err != nil {
			failed++
			continue
		}

		if err := d.Sess.GuildBanCreateWithReason(gid, id, fmt.Sprintf("[%s] - Mass ban", author), 7); err != nil {
			failed++
			continue
		}

		success++
	}

	return fmt.Sprintf("Banned: %d. Failed: %d. Invalid IDs: %d.", success, failed, invalid)
}

func unban(d *discord.Discord, gid, id string) (*discordgo.MessageEmbed, error) {
	if !iutils.ValidID(id) {
		return nil, bot.UserError("Enter a valid user ID.")
	}

	if err := d.Sess.GuildBanDelete(gid, id); err != nil {
		return nil, bot.UserError("I could not unban that user.")
	}

	return builders.NewEmbedBuilder().
		WithDescription(fmt.Sprintf("**Unbanned** <@%s> (%s)", id, id)).
		WithOkColor().
		Build(), nil
}

func (m *module) ban(
	d *discord.Discord,
	gid string,
	author *discordgo.User,
	actor *discordgo.Member,
	target *discordgo.User,
	reason string,
	days int,
) (*discordgo.MessageEmbed, error) {
	member, err := banTarget(d, gid, author, actor, target.ID)
	if err != nil {
		return nil, err
	}
	// Notify before removing the member, while the bot still shares this guild.
	if member != nil {
		if channel, err := d.Sess.UserChannelCreate(target.ID); err == nil {
			if g, err := d.Guild(gid); err == nil {
				text := "You have been banned from " + g.Name
				if reason != "" {
					text += " for the following reason:\n" + reason
				}

				_, _ = d.Sess.ChannelMessageSend(channel.ID, text)
			}
		}
	}

	if err := d.Sess.GuildBanCreateWithReason(gid, target.ID, fmt.Sprintf("%v - %v", author, reason), days); err != nil {
		return nil, bot.UserError("I could not ban that user!")
	}

	embed := builders.NewEmbedBuilder().
		WithTitle("User banned").
		WithOkColor().
		AddField("Username", target.Mention(), true).
		AddField("ID", target.ID, true)
	warns, err := m.db.GetMemberWarns(gid, target.ID)
	if err != nil {
		embed.WithDescription("The ban succeeded, but I couldn't retrieve warnings.")
	}

	now := time.Now()
	for _, warn := range warns {
		warn.IsValid = false
		warn.ClearedByID = &d.BotUser().ID
		warn.ClearedAt = &now
		if err := m.db.UpdateMemberWarn(warn); err != nil {
			m.Logger.Error("Updating warn failed", "error", err, "warnID", warn.UID)
			embed.WithDescription("The ban succeeded, but I couldn't clear all warnings.")
		}
	}

	return embed.Build(), nil
}
