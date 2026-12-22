package utility

import (
	"fmt"
	"time"

	"github.com/bwmarrin/discordgo"
	iutils "github.com/intrntsrfr/meido/internal/utils"
	"github.com/intrntsrfr/meido/pkg/mio/bot"
	"github.com/intrntsrfr/meido/pkg/mio/discord"
	"github.com/intrntsrfr/meido/pkg/utils/builders"
)

func profileEmbed(
	kind string,
	server bool,
	user *discordgo.User,
	member *discordgo.Member,
	color int,
) (*discordgo.MessageEmbed, error) {
	var url string

	switch {
	case server && member == nil:
		return nil, bot.UserError("That user isn't a member of this server.")
	case server && kind == "avatar":
		if member.Avatar != "" {
			url = member.AvatarURL("1024")
		}
	case server:
		if member.Banner != "" {
			url = member.BannerURL("1024")
		}
	case kind == "avatar":
		url = user.AvatarURL("1024")
	case user.Banner != "":
		url = user.BannerURL("1024")
	}

	if url == "" {
		if server {
			kind = "server " + kind
		}

		return nil, bot.UserError(fmt.Sprintf("**%v** doesn't have a %s!", user, kind))
	}

	return builders.NewEmbedBuilder().
		WithTitle(user.String()).
		WithImageUrl(url).
		WithColor(color).
		Build(), nil
}

func replyProfile(msg *discord.DiscordMessage, kind string, user *discordgo.User, member *discordgo.Member) {
	embed, err := profileEmbed(kind, member != nil, user, member, msg.Discord.HighestColor(msg.GuildID(), user.ID))
	if err != nil {
		_, _ = msg.Reply(err.Error())
		return
	}

	if member != nil {
		kind += " server:true"
	}

	_, _ = msg.ReplyEmbed(iutils.PrefixNotice(embed, kind))
}

func profileSlash(m *module, kind string) *bot.ModuleApplicationCommand {
	cmd := bot.NewSlashCommand(m, kind).
		Description("Show your "+kind+" or another user's "+kind).
		Cooldown(time.Second, bot.CooldownScopeChannel).
		AddOption(&discordgo.ApplicationCommandOption{
			Name:        "user",
			Description: "Whose " + kind + " to show (defaults to you)",
			Type:        discordgo.ApplicationCommandOptionUser,
		}).
		AddOption(&discordgo.ApplicationCommandOption{
			Name:        "server",
			Description: "Show the server-specific " + kind,
			Type:        discordgo.ApplicationCommandOptionBoolean,
		}).
		AddOption(&discordgo.ApplicationCommandOption{
			Name:        "id",
			Description: "User ID instead of the user picker",
			Type:        discordgo.ApplicationCommandOptionString,
		})

	run := func(it *discord.DiscordApplicationCommand) error {
		server := false
		var err error

		if it.HasOption("server") {
			server, err = it.OptionBool("server")
			if err != nil {
				return err
			}
		}

		if server && it.IsDM() {
			return bot.UserError("Server profiles are only available in a server.")
		}

		if it.HasOption("id") && it.HasOption("user") {
			return bot.UserError("Choose a user or enter an ID, not both.")
		}

		if err := it.Defer(); err != nil {
			return err
		}

		member := it.Interaction.Member
		user := it.Interaction.User
		if member != nil {
			user = member.User
		}

		switch {
		case it.HasOption("id"):
			id, err := it.OptionString("id")
			if err != nil || !iutils.ValidID(id) {
				return bot.UserError("Enter a valid user ID.")
			}

			member = nil
			user = &discordgo.User{ID: id}

		case it.HasOption("user"):
			user, err = it.OptionUser("user")
			if err != nil {
				return bot.UserError("Could not find that user.")
			}

			member, _ = it.OptionMember("user")
		}

		if user == nil {
			return bot.UserError("Could not find that user.")
		}

		if server {
			// The interaction may omit the guild banner or avatar.
			if member == nil || (kind == "banner" && member.Banner == "") || (kind == "avatar" && member.Avatar == "") {
				member, err = it.Discord.FetchMember(it.GuildID(), user.ID, discordgo.WithContext(it.Context()))
				if err != nil {
					return bot.UserError("Could not load that server profile.")
				}
			}

			profile := *member
			profile.GuildID = it.GuildID()
			member = &profile
			user = member.User
		} else if kind == "banner" || it.HasOption("id") {
			user, err = it.Sess.User(user.ID, discordgo.WithContext(it.Context()))
			if err != nil {
				return bot.UserError("Could not load that profile.")
			}
		}

		color := 0
		if member != nil {
			color, _ = it.Discord.MemberHighestColor(it.GuildID(), member)
		}

		embed, err := profileEmbed(kind, server, user, member, color)
		if err != nil {
			return err
		}

		return iutils.EditEmbed(it, embed)
	}

	return cmd.Handle(run).Build()
}
