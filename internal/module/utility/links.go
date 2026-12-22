package utility

import (
	"fmt"
	"time"

	"github.com/bwmarrin/discordgo"
	iutils "github.com/intrntsrfr/meido/internal/utils"
	"github.com/intrntsrfr/meido/pkg/mio/bot"
	"github.com/intrntsrfr/meido/pkg/mio/discord"
	"github.com/intrntsrfr/meido/pkg/utils"
)

func newIDTimestampSlash(m *module) *bot.ModuleApplicationCommand {
	cmd := bot.NewSlashCommand(m, "idtimestamp").
		Description("Convert a Discord ID to its creation time").
		AddOption(&discordgo.ApplicationCommandOption{
			Name:        "id",
			Description: "Discord ID (defaults to your user ID)",
			Type:        discordgo.ApplicationCommandOptionString,
		})

	run := func(it *discord.DiscordApplicationCommand) error {
		id := it.AuthorID()
		if it.HasOption("id") {
			input, err := it.OptionString("id")
			if err != nil {
				return err
			}
			id = input
		}

		created := utils.IDToTimestamp(id)
		if !iutils.ValidID(id) || created.Unix() == 0 {
			return bot.UserError("Enter a valid Discord ID.")
		}
		return it.Respond(fmt.Sprintf("<t:%d>", created.Unix()))
	}

	return cmd.Handle(run).Build()
}

func inviteText(id string) string {
	link := "https://discord.com/oauth2/authorize?client_id=" + id + "&scope=bot%20applications.commands"
	return "Invite me to your server: <" + link + ">\nSupport server: https://discord.gg/KgMEGK3"
}

func newInviteSlash(m *module) *bot.ModuleApplicationCommand {
	cmd := bot.NewSlashCommand(m, "invite").
		Description("Invite Meido or join the support server").
		Cooldown(time.Second, bot.CooldownScopeChannel)

	run := func(it *discord.DiscordApplicationCommand) error {
		return it.Respond(inviteText(it.Discord.BotUser().ID))
	}

	return cmd.Handle(run).Build()
}
