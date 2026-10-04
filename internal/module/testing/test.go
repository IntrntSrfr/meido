package testing

import (
	"fmt"
	"math/rand"
	"time"

	"github.com/bwmarrin/discordgo"
	"github.com/intrntsrfr/meido/pkg/mio"
	"github.com/intrntsrfr/meido/pkg/mio/bot"
	"github.com/intrntsrfr/meido/pkg/mio/discord"
)

type module struct {
	*bot.ModuleBase
}

func New(b *bot.Bot, logger mio.Logger) bot.Module {
	logger = logger.Named("Testing")
	return &module{
		ModuleBase: bot.NewModule(b, "Testing", logger),
	}
}

func (m *module) Hook() error {
	if err := m.RegisterCommands(newTestCommand(m)); err != nil {
		return err
	}
	if err := m.RegisterApplicationCommands(newSlashCommand(m)); err != nil {
		return err
	}
	return nil
}

func newTestCommand(m *module) *bot.ModuleCommand {
	return &bot.ModuleCommand{
		Mod:              m,
		Name:             "test",
		Description:      "This is an incredible test command",
		Triggers:         []string{"m?test"},
		Usage:            "m?test",
		Cooldown:         time.Second * 2,
		CooldownScope:    bot.CooldownScopeChannel,
		RequiredPerms:    0,
		CheckBotPerms:    false,
		RequiresUserType: bot.UserTypeAny,
		AllowedTypes:     discord.MessageTypeCreate,
		AllowDMs:         true,
		Enabled:          true,
		Execute: func(msg *discord.DiscordMessage) {
			_, _ = msg.Reply("test")
		},
	}
}

func newSlashCommand(m *module) *bot.ModuleApplicationCommand {
	userSubcommand := func(action string) *bot.SubcommandBuilder {
		return bot.Subcommand(action, action+" permissions for a user").
			AddOption(&discordgo.ApplicationCommandOption{Name: "user", Description: "Target user", Type: discordgo.ApplicationCommandOptionUser, Required: true}).
			Handle(func(it *discord.DiscordApplicationCommand) error {
				user, err := it.OptionUser("user")
				if err != nil {
					return err
				}
				return it.Respond(fmt.Sprintf("%s %s", action, user.Mention()))
			})
	}
	roleSubcommand := func(action string) *bot.SubcommandBuilder {
		return bot.Subcommand(action, action+" permissions for a role").
			AddOption(&discordgo.ApplicationCommandOption{Name: "role", Description: "Target role", Type: discordgo.ApplicationCommandOptionRole, Required: true}).
			Handle(func(it *discord.DiscordApplicationCommand) error {
				role, err := it.OptionRole("role")
				if err != nil {
					return err
				}
				return it.Respond(fmt.Sprintf("%s %s", action, role.Mention()))
			})
	}
	return bot.NewSlashCommand(m, "permissions").
		Description("Get or edit permissions for a user or a role").
		Group("user", "Get or edit permissions for a user", userSubcommand("get"), userSubcommand("edit")).
		Group("role", "Get or edit permissions for a role", roleSubcommand("get"), roleSubcommand("edit")).
		GuildOnly().Build()
}

func newMonkeyCommand(m *module) *bot.ModuleCommand {
	return &bot.ModuleCommand{
		Mod:              m,
		Name:             "monkey",
		Description:      "Monkey",
		Triggers:         []string{"m?monkey", "m?monke", "m?monki", "m?monky"},
		Usage:            "m?monkey",
		Cooldown:         time.Second * 2,
		CooldownScope:    bot.CooldownScopeUser,
		RequiredPerms:    0,
		CheckBotPerms:    false,
		RequiresUserType: bot.UserTypeAny,
		AllowedTypes:     discord.MessageTypeCreate,
		AllowDMs:         true,
		Enabled:          true,
		Execute:          m.monkeyCommand,
	}
}

func (m *module) monkeyCommand(msg *discord.DiscordMessage) {
	_, _ = msg.Reply(monkeys[rand.Intn(len(monkeys))])
}

var monkeys = []string{
	"🐒",
	"🐒💨",
	"🔫🐒",
	"🎷🐒",
	"\U0001F9FB🖊️🐒",
	"🐒🚿",
	"🐒\n🚽",
	"🍌🐒",
	"🥁🐒",
	"\U0001FA98🐒",
	"🏓🐒",
	"🏸🐒",
	"🏀🐒",
	"🔨🐒",
	"⛏️🐒",
	"\U0001FAA0🐒",
	"👑\n🐒",
}
