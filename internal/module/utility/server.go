package utility

import (
	"fmt"
	"time"

	"github.com/bwmarrin/discordgo"
	"github.com/intrntsrfr/meido/pkg/mio/bot"
	"github.com/intrntsrfr/meido/pkg/mio/discord"
	"github.com/intrntsrfr/meido/pkg/utils"
	"github.com/intrntsrfr/meido/pkg/utils/builders"
)

func newServerCommand(m *module) *bot.ModuleCommand {
	return &bot.ModuleCommand{
		Mod:              m,
		Name:             "server",
		Description:      "Displays information about the server",
		Triggers:         []string{"m?server"},
		Usage:            "m?server",
		Cooldown:         time.Second * 5,
		CooldownScope:    bot.CooldownScopeChannel,
		RequiredPerms:    0,
		CheckBotPerms:    false,
		RequiresUserType: bot.UserTypeAny,
		AllowedTypes:     discord.MessageTypeCreate,
		AllowDMs:         false,
		Enabled:          true,
		Execute:          serverReply("info"),
	}
}

func newServerSplashCommand(m *module) *bot.ModuleCommand {
	return &bot.ModuleCommand{
		Mod:              m,
		Name:             "serversplash",
		Description:      "Displays server splash if one exists",
		Triggers:         []string{"m?serversplash"},
		Usage:            "m?serversplash",
		Cooldown:         time.Second * 5,
		CooldownScope:    bot.CooldownScopeChannel,
		RequiredPerms:    0,
		CheckBotPerms:    false,
		RequiresUserType: bot.UserTypeAny,
		AllowedTypes:     discord.MessageTypeCreate,
		AllowDMs:         false,
		Enabled:          true,
		Execute:          serverReply("splash"),
	}
}

func newServerIconCommand(m *module) *bot.ModuleCommand {
	return &bot.ModuleCommand{
		Mod:              m,
		Name:             "servericon",
		Description:      "Displays server icon, if one exists",
		Triggers:         []string{"m?servericon", "m?si", ">si"},
		Usage:            "m?servericon",
		Cooldown:         time.Second * 5,
		CooldownScope:    bot.CooldownScopeChannel,
		RequiredPerms:    0,
		CheckBotPerms:    false,
		RequiresUserType: bot.UserTypeAny,
		AllowedTypes:     discord.MessageTypeCreate,
		AllowDMs:         false,
		Enabled:          true,
		Execute:          serverReply("icon"),
	}
}

func newServerBannerCommand(m *module) *bot.ModuleCommand {
	return &bot.ModuleCommand{
		Mod:              m,
		Name:             "serverbanner",
		Description:      "Displays server banner if one exists",
		Triggers:         []string{"m?serverbanner"},
		Usage:            "m?serverbanner",
		Cooldown:         time.Second * 5,
		CooldownScope:    bot.CooldownScopeChannel,
		RequiredPerms:    0,
		CheckBotPerms:    false,
		RequiresUserType: bot.UserTypeAny,
		AllowedTypes:     discord.MessageTypeCreate,
		AllowDMs:         false,
		Enabled:          true,
		Execute:          serverReply("banner"),
	}
}

func serverReply(action string) func(*discord.DiscordMessage) {
	return func(msg *discord.DiscordMessage) {
		embed, err := serverEmbed(msg.Discord, msg.GuildID(), action)
		if err != nil {
			_, _ = msg.Reply(err.Error())
			return
		}
		_, _ = msg.ReplyEmbed(embed)
	}
}

func newServerSlash(m *module) *bot.ModuleApplicationCommand {
	cmd := bot.NewSlashCommand(m, "server").
		Description("Show server information and images").
		GuildOnly().
		Cooldown(5*time.Second, bot.CooldownScopeChannel)

	for _, action := range []string{"info", "icon", "banner", "splash"} {
		run := func(it *discord.DiscordApplicationCommand) error {
			embed, err := serverEmbed(it.Discord, it.GuildID(), action)
			if err != nil {
				return err
			}
			return it.RespondEmbed(embed)
		}

		cmd.AddSubcommand(bot.Subcommand(action, "Show the server "+action).Handle(run))
	}

	return cmd.Build()
}

func serverEmbed(d *discord.Discord, guildID, action string) (*discordgo.MessageEmbed, error) {
	guild, err := d.Guild(guildID)
	if err != nil {
		return nil, bot.UserError("Could not load the server.")
	}

	var url string
	switch action {
	case "info":
		return serverInfo(guild), nil
	case "icon":
		url = guild.IconURL("1024")
	case "banner":
		url = guild.BannerURL("2048")
	case "splash":
		if guild.Splash != "" {
			url = fmt.Sprintf("https://cdn.discordapp.com/splashes/%s/%s.png?size=2048",
				guild.ID, guild.Splash)
		}
	}

	if url == "" {
		return nil, bot.UserError("This server has no " + action + ".")
	}

	embed := builders.NewEmbedBuilder().
		WithTitle(guild.Name).
		WithOkColor().
		WithImageUrl(url)

	return embed.Build(), nil
}

func serverInfo(guild *discordgo.Guild) *discordgo.MessageEmbed {
	var text, voice int
	for _, channel := range guild.Channels {
		switch channel.Type {
		case discordgo.ChannelTypeGuildText:
			text++
		case discordgo.ChannelTypeGuildVoice:
			voice++
		}
	}

	channels := fmt.Sprintf("Total: %d\nText: %d\nVoice: %d", len(guild.Channels), text, voice)
	created := utils.IDToTimestamp(guild.ID)
	embed := builders.NewEmbedBuilder().
		WithAuthor(guild.Name, guild.IconURL("256")).
		WithOkColor().
		AddField("Owner", fmt.Sprintf("<@%s>\n(%s)", guild.OwnerID, guild.OwnerID), false).
		AddField("Creation date", fmt.Sprintf("<t:%d:R>", created.Unix()), false).
		AddField("Approx. members", fmt.Sprint(guild.MemberCount), true).
		AddField("Channels", channels, true).
		AddField("Roles", fmt.Sprintf("%d roles", len(guild.Roles)), true)

	if guild.Icon != "" {
		embed.WithThumbnail(guild.IconURL("256"))
	}
	return embed.Build()
}
