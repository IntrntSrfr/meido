package moderation

import (
	"fmt"
	"time"

	"github.com/bwmarrin/discordgo"
	iutils "github.com/intrntsrfr/meido/internal/utils"
	"github.com/intrntsrfr/meido/pkg/mio/bot"
	"github.com/intrntsrfr/meido/pkg/mio/discord"
	"github.com/intrntsrfr/meido/pkg/utils/builders"
)

func userOption(required bool) *discordgo.ApplicationCommandOption {
	return &discordgo.ApplicationCommandOption{
		Name:        "user",
		Description: "Target user",
		Type:        discordgo.ApplicationCommandOptionUser,
		Required:    required,
	}
}

func reasonOption(required bool) *discordgo.ApplicationCommandOption {
	return &discordgo.ApplicationCommandOption{
		Name:        "reason",
		Description: "Reason for this action",
		Type:        discordgo.ApplicationCommandOptionString,
		Required:    required,
		MaxLength:   400,
	}
}

func memberCommand(
	m *module,
	name, description string,
	permission int64,
	delay time.Duration,
) *bot.ModuleApplicationCommandBuilder {
	return bot.NewSlashCommand(m, name).
		Description(description).
		GuildOnly().
		DefaultMemberPermissions(permission).
		RequireUserPermissions(permission).
		RequireBotPermissions(permission).
		Cooldown(delay, bot.CooldownScopeChannel).
		AddOption(userOption(true))
}

func actionTarget(it *discord.DiscordApplicationCommand) (*discordgo.Member, error) {
	target, err := it.OptionMember("user")
	if err != nil {
		return nil, bot.UserError("Choose a member of this server.")
	}

	if target.User.ID == it.AuthorID() || target.User.ID == it.Discord.BotUser().ID {
		return nil, bot.UserError("You can't target yourself or this bot.")
	}

	if !it.Discord.TargetRoleIsLowest(it.GuildID(), it.Interaction.Member, target) {
		return nil, bot.UserError("The member must be below both you and me in the role hierarchy.")
	}
	return target, nil
}

func newKickSlash(m *module) *bot.ModuleApplicationCommand {
	cmd := memberCommand(m, "kick", "Kick a member", discordgo.PermissionKickMembers, 2*time.Second).
		AddOption(reasonOption(false))

	run := func(it *discord.DiscordApplicationCommand) error {
		if err := it.Defer(); err != nil {
			return err
		}

		target, err := actionTarget(it)
		if err != nil {
			return err
		}
		reason, _ := it.OptionString("reason")

		embed, err := kick(it.Discord, it.GuildID(), it.Interaction.Member.User, target, reason)
		if err != nil {
			return err
		}
		return iutils.EditEmbed(it, embed)
	}

	return cmd.Handle(run).Build()
}

func kick(d *discord.Discord, guildID string, author *discordgo.User,
	target *discordgo.Member, reason string) (*discordgo.MessageEmbed, error) {
	guild, err := d.Guild(guildID)
	if err != nil {
		return nil, bot.UserError("Could not load the server.")
	}

	channel, err := d.Sess.UserChannelCreate(target.User.ID)
	if err == nil {
		text := fmt.Sprintf("You have been kicked from %v.", guild.Name)
		if reason != "" {
			text += "\nReason: " + reason
		}
		_, _ = d.Sess.ChannelMessageSend(channel.ID, text)
	}

	audit := fmt.Sprintf("%v - %v", author, reason)
	if err := d.Sess.GuildMemberDeleteWithReason(guildID, target.User.ID, audit); err != nil {
		return nil, bot.UserError("I couldn't kick that member.")
	}

	embed := builders.NewEmbedBuilder().
		WithTitle("User kicked").
		WithOkColor().
		AddField("Username", target.Mention(), true).
		AddField("ID", target.User.ID, true)

	return embed.Build(), nil
}

func muteDuration(input string) (time.Duration, error) {
	duration, err := time.ParseDuration(input)
	if err != nil || duration < time.Minute || duration > 28*24*time.Hour {
		return 0, bot.UserError("Choose a duration from 1m to 672h, for example 1h30m.")
	}
	return duration, nil
}

func newTimeoutSlash(m *module, name string) *bot.ModuleApplicationCommand {
	description := "Remove a member's timeout"
	if name == "mute" {
		description = "Time out a member"
	}

	cmd := memberCommand(m, name, description, discordgo.PermissionModerateMembers, time.Second)
	if name == "mute" {
		cmd.AddOption(&discordgo.ApplicationCommandOption{
			Name:        "duration",
			Description: "Duration from 1m to 672h, for example 1h30m",
			Type:        discordgo.ApplicationCommandOptionString,
			Required:    true,
		}).AddOption(reasonOption(false))
	}

	run := func(it *discord.DiscordApplicationCommand) error {
		var until *time.Time
		var duration time.Duration
		if name == "mute" {
			input, err := it.OptionString("duration")
			if err != nil {
				return err
			}

			duration, err = muteDuration(input)
			if err != nil {
				return err
			}
			end := time.Now().Add(duration)
			until = &end
		}

		if err := it.Defer(); err != nil {
			return err
		}

		target, err := actionTarget(it)
		if err != nil {
			return err
		}

		reason, _ := it.OptionString("reason")
		audit := fmt.Sprintf("%v - %v", it.Interaction.Member.User, reason)
		err = it.Sess.GuildMemberTimeout(it.GuildID(), target.User.ID, until,
			discordgo.WithAuditLogReason(audit))
		if err != nil {
			return bot.UserError("I couldn't update that member's timeout.")
		}

		if until == nil {
			return it.EditResponse(fmt.Sprintf("Unmuted %v.", target.User))
		}
		return it.EditResponse(fmt.Sprintf("%v has been timed out for %v.", target.User, duration))
	}

	return cmd.Handle(run).Build()
}
