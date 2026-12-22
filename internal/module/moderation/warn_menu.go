package moderation

import (
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/bwmarrin/discordgo"
	"github.com/intrntsrfr/meido/pkg/mio/bot"
	"github.com/intrntsrfr/meido/pkg/mio/discord"
	"github.com/intrntsrfr/meido/pkg/utils/builders"
)

func (m *module) warningMenu(it *discord.DiscordApplicationCommand) error {
	if err := requireWarningPermission(it, discordgo.PermissionBanMembers); err != nil {
		return err
	}
	user, err := it.OptionUser("user")
	if err != nil {
		return err
	}

	if err := it.DeferEphemeral(); err != nil {
		return err
	}
	clearAll := it.CommandPath() == "warn:clear"
	menu, err := m.warningPrompt(it.GuildID(), it.AuthorID(), user, clearAll)
	if err != nil {
		return err
	}

	_, err = it.EditResponseComplex(&discordgo.WebhookEdit{
		Content:    &menu.Content,
		Components: &menu.Components,
	})
	return err
}

func (m *module) warningPrompt(guildID, owner string, user *discordgo.User,
	clearAll bool) (*discordgo.MessageSend, error) {
	warnings, err := m.db.GetMemberWarnsIfActive(guildID, user.ID)
	if err != nil {
		return nil, err
	}
	if len(warnings) == 0 {
		return nil, bot.UserError("No active warnings.")
	}

	// A confirmation must never clear a warning issued after the prompt.
	latest := 0
	for _, warning := range warnings {
		latest = max(latest, warning.UID)
	}

	expires := time.Now().Add(2 * time.Minute).Unix()
	suffix := fmt.Sprintf(":%s:%s:%d:%d", owner, user.ID, latest, expires)
	buttons := builders.NewActionRowBuilder()
	menu := builders.NewMessageSendBuilder()

	if clearAll {
		menu.Content(fmt.Sprintf("Clear all %d active warnings for %s?", len(warnings), user))
		buttons.AddButton("Clear warnings", discordgo.DangerButton, "warn:clear"+suffix)
	} else {
		menu.Content(fmt.Sprintf("Choose a warning to remove from %s.", user))
		var options []discordgo.SelectMenuOption
		for _, warning := range warnings[:min(len(warnings), 25)] {
			reason := []rune(strings.Join(strings.Fields(warning.Reason), " "))
			options = append(options, discordgo.SelectMenuOption{
				Label:       fmt.Sprintf("#%d · %s", warning.UID, warning.GivenAt.Format(time.DateOnly)),
				Description: string(reason[:min(len(reason), 50)]),
				Value:       strconv.Itoa(warning.UID),
			})
		}

		selectMenu := builders.NewActionRowBuilder().
			AddSelectMenu("Choose a warning", options, "warn:remove"+suffix).
			Build()
		menu.AddActionRow(selectMenu)
	}

	buttons.AddButton("Cancel", discordgo.SecondaryButton, "warn:cancel"+suffix)
	return menu.AddActionRow(buttons.Build()).Build(), nil
}

func (m *module) handleWarningMenu(it *discord.DiscordMessageComponent) error {
	expires, err := it.ParamInt("expires")
	if err != nil || time.Now().Unix() >= int64(expires) {
		return bot.UserError("This menu expired. Run the command again.")
	}

	latest, err := it.ParamInt("latest")
	if err != nil || latest <= 0 {
		return bot.UserError("Invalid warning selection.")
	}

	selected := 0
	switch it.Param("action") {
	case "cancel":
		return it.UpdateMessageComplex(&discordgo.InteractionResponseData{
			Content:    "Cancelled.",
			Components: []discordgo.MessageComponent{},
		})
	case "remove":
		if len(it.Data.Values) != 1 {
			return bot.UserError("Choose one warning.")
		}
		selected, err = strconv.Atoi(it.Data.Values[0])
		if err != nil || selected <= 0 || selected > latest {
			return bot.UserError("Invalid warning selection.")
		}
	case "clear":
		// Zero selects all active warnings up to the confirmation's upper bound.
	default:
		return bot.UserError("Invalid action.")
	}

	if err := it.DeferUpdate(); err != nil {
		return err
	}

	count, err := m.db.ClearWarnings(it.GuildID(), it.Param("target"), it.AuthorID(), selected, latest)
	text := fmt.Sprintf("Warnings removed: %d.", count)
	if err != nil {
		text = "I couldn't clear the warnings. Please try again."
	} else if count == 0 {
		text = "Those warnings are no longer active."
	}

	_, err = it.EditResponseComplex(&discordgo.WebhookEdit{
		Content:    &text,
		Components: &[]discordgo.MessageComponent{},
	})
	return err
}
