package bot_test

import (
	"context"
	"fmt"
	"time"

	"github.com/bwmarrin/discordgo"
	"github.com/intrntsrfr/meido/pkg/mio"
	"github.com/intrntsrfr/meido/pkg/mio/bot"
	"github.com/intrntsrfr/meido/pkg/mio/discord"
	"github.com/intrntsrfr/meido/pkg/utils"
)

type exampleModule struct{ *bot.ModuleBase }

// Hook registers everything before Bot.Run. No Discord connection is needed to
// construct a module or validate its interaction definitions.
func (m *exampleModule) Hook() error {
	lookup := bot.NewSlashCommand(m, "lookup").Description("Look something up").
		Handle(func(it *discord.DiscordApplicationCommand) error {
			if err := it.DeferEphemeral(); err != nil {
				return err
			}
			result, err := exampleLookup(it.Context())
			if err != nil {
				return err
			}
			return it.EditResponse(result)
		}).Build()

	purge := bot.NewSlashCommand(m, "purge").Description("Clear recent messages").
		DefaultMemberPermissions(discordgo.PermissionManageMessages).
		RequireUserPermissions(discordgo.PermissionManageMessages).
		RequireBotPermissions(discordgo.PermissionManageMessages).
		GuildOnly().Cooldown(5*time.Second, bot.CooldownScopeUser).
		Handle(func(it *discord.DiscordApplicationCommand) error {
			// Perform the operation here; return failures to the framework.
			return it.RespondEphemeral("Permission checks passed.")
		}).Build()

	permissions := bot.NewSlashCommand(m, "permissions").Description("Inspect permissions").
		Group("user", "User permissions",
			bot.Subcommand("get", "Get permissions").
				AddOption(&discordgo.ApplicationCommandOption{Name: "user", Description: "Target user", Type: discordgo.ApplicationCommandOptionUser, Required: true}).
				Handle(func(it *discord.DiscordApplicationCommand) error {
					user, err := it.OptionUser("user")
					if err != nil {
						return err
					}
					return it.Respond("Selected " + user.Mention())
				}),
		).Build()

	tag := bot.NewSlashCommand(m, "tag").Description("Show a saved tag").
		AddOption(&discordgo.ApplicationCommandOption{Name: "name", Description: "Tag name", Type: discordgo.ApplicationCommandOptionString, Required: true}).
		Autocomplete("name", func(it *discord.DiscordAutocomplete) error {
			return it.SuggestStrings(it.FocusedValue() + "-example")
		}).Handle(func(it *discord.DiscordApplicationCommand) error {
		name, err := it.OptionString("name")
		if err != nil {
			return err
		}
		return it.Respond(name)
	}).Build()

	feedback := bot.NewSlashCommand(m, "feedback").Description("Leave feedback").
		Handle(func(it *discord.DiscordApplicationCommand) error {
			return it.OpenModal(&discordgo.InteractionResponseData{
				CustomID: "feedback:" + it.AuthorID(), Title: "Feedback",
				Components: []discordgo.MessageComponent{discordgo.ActionsRow{Components: []discordgo.MessageComponent{
					discordgo.TextInput{CustomID: "body", Label: "Your feedback", Style: discordgo.TextInputParagraph, Required: true},
				}}},
			})
		}).Build()

	if err := m.RegisterApplicationCommands(lookup, purge, permissions, tag, feedback); err != nil {
		return err
	}
	if err := m.Component("help:{owner}:{page}").RequireAuthor("owner").
		Handle(func(it *discord.DiscordMessageComponent) error {
			page, err := it.ParamInt("page")
			if err != nil {
				return bot.UserError("Invalid page.")
			}
			return it.UpdateMessageComplex(&discordgo.InteractionResponseData{Content: fmt.Sprintf("Page %d", page)})
		}); err != nil {
		return err
	}
	return m.Modal("feedback:{owner}").RequireAuthor("owner").
		Handle(func(it *discord.DiscordModalSubmit) error {
			body, err := it.RequiredText("body")
			if err != nil {
				return bot.UserError("Please enter feedback.")
			}
			if len(body) > 2000 {
				return bot.UserError("Please keep feedback under 2,000 characters.")
			}
			return it.RespondEphemeral("Thanks for your feedback.")
		})
}
func exampleLookup(ctx context.Context) (string, error) {
	if err := ctx.Err(); err != nil {
		return "", err
	}
	return "Lookup complete.", nil
}
func ExampleModuleBase_interactions() {
	config := utils.NewConfig()
	config.Set("shards", 1)
	b := bot.NewBotBuilder(config).WithLogger(mio.NewDiscardLogger()).Build()
	m := &exampleModule{ModuleBase: bot.NewModule(b, "example", mio.NewDiscardLogger())}
	b.RegisterModule(m)
	fmt.Println(b.ValidateInteractions())
	fmt.Println(len(m.ApplicationCommands()), len(m.MessageComponents()), len(m.ModalSubmits()))
	// Output:
	// <nil>
	// 5 1 1
}
