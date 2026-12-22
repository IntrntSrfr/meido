package administration

import (
	"encoding/json"
	"strings"
	"time"

	"github.com/bwmarrin/discordgo"
	iutils "github.com/intrntsrfr/meido/internal/utils"
	"github.com/intrntsrfr/meido/pkg/mio/bot"
	"github.com/intrntsrfr/meido/pkg/mio/discord"
)

func newMessageSlash(m *module) *bot.ModuleApplicationCommand {
	cmd := bot.NewSlashCommand(m, "msg").
		Description("Send a message to a channel (bot owner only)").
		RequireBotOwner().
		AddOption(&discordgo.ApplicationCommandOption{
			Name:        "channel",
			Description: "Destination channel ID",
			Type:        discordgo.ApplicationCommandOptionString,
			Required:    true,
		}).
		AddOption(&discordgo.ApplicationCommandOption{
			Name:        "message",
			Description: "Plain text or a JSON message object",
			Type:        discordgo.ApplicationCommandOptionString,
			Required:    true,
		})

	run := func(it *discord.DiscordApplicationCommand) error {
		channel, err := it.OptionString("channel")
		if err != nil {
			return err
		}
		message, err := it.OptionString("message")
		if err != nil {
			return err
		}

		if err := it.DeferEphemeral(); err != nil {
			return err
		}
		return it.EditResponse(sendMessage(it.Sess, channel, message))
	}

	return cmd.Handle(run).Build()
}

func sendMessage(session discord.DiscordSession, channelID, content string) string {
	if !iutils.ValidID(channelID) || strings.TrimSpace(content) == "" {
		return "Enter a channel ID and message."
	}

	data := &discordgo.MessageSend{Content: content}
	if strings.HasPrefix(strings.TrimSpace(content), "{") {
		data.Content = ""
		if err := json.Unmarshal([]byte(content), data); err != nil {
			return "Invalid JSON message."
		}
	}

	if _, err := session.ChannelMessageSendComplex(channelID, data); err != nil {
		return "Could not deliver message."
	}
	return "Message delivered."
}

func newToggleSlash(m *module) *bot.ModuleApplicationCommand {
	cmd := bot.NewSlashCommand(m, "togglecommand").
		Description("Enable or disable a command until restart (bot owner only)").
		RequireBotOwner().
		Cooldown(2*time.Second, bot.CooldownScopeChannel).
		AddOption(&discordgo.ApplicationCommandOption{
			Name:        "command",
			Description: "Application command name, or a prefix trigger such as m?ping",
			Type:        discordgo.ApplicationCommandOptionString,
			Required:    true,
		})

	run := func(it *discord.DiscordApplicationCommand) error {
		name, err := it.OptionString("command")
		if err != nil {
			return err
		}
		return it.RespondEphemeral(m.toggle(name, true))
	}

	return cmd.Handle(run).Build()
}

func (m *module) toggle(name string, preferSlash bool) string {
	name = strings.TrimSpace(name)
	explicit := strings.HasPrefix(name, "/")
	name = strings.TrimPrefix(name, "/")

	if name == "" {
		return "Enter a command name."
	}

	if preferSlash || explicit {
		cmd, err := m.Bot.FindApplicationCommand(name)
		if err == nil {
			if cmd.Name == "togglecommand" {
				return "You can't disable togglecommand."
			}
			return toggleResult("/"+cmd.Name, cmd.Toggle())
		}
		if explicit {
			return "Command not found."
		}
	}

	cmd, err := m.Bot.FindCommand(name)
	if err != nil {
		return "Command not found."
	}
	if cmd.Name == "togglecommand" {
		return "You can't disable togglecommand."
	}
	return toggleResult(cmd.Name, cmd.Toggle())
}

func toggleResult(name string, enabled bool) string {
	if enabled {
		return "Enabled " + name + "."
	}
	return "Disabled " + name + "."
}
