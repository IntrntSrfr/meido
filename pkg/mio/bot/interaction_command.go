package bot

import (
	"fmt"
	"strings"
	"sync"
	"time"

	"github.com/bwmarrin/discordgo"
	"github.com/intrntsrfr/meido/pkg/mio/discord"
)

type ApplicationHandler func(*discord.DiscordApplicationCommand) error
type AutocompleteHandler func(*discord.DiscordAutocomplete) error

// InteractionPolicy is configured before the bot starts.
type InteractionPolicy struct {
	Enabled         bool
	GuildOnly       bool
	BotOwnerOnly    bool
	UserPermissions int64
	BotPermissions  int64
	Cooldown        time.Duration
	CooldownScope   CooldownScope
	AuthorParam     string
}

type ModuleApplicationCommand struct {
	enabledMu sync.Mutex
	*discordgo.ApplicationCommand
	InteractionPolicy
	Mod          Module
	Handle       ApplicationHandler `json:"-"`
	handlers     map[string]ApplicationHandler
	autocomplete map[string]map[string]AutocompleteHandler
}

// Toggle affects dispatch without changing the registration on Discord.
func (cmd *ModuleApplicationCommand) Toggle() bool {
	cmd.enabledMu.Lock()
	defer cmd.enabledMu.Unlock()

	cmd.Enabled = !cmd.Enabled
	return cmd.Enabled
}

type ModuleMessageComponent struct {
	InteractionPolicy
	Mod    Module
	Name   string
	Handle func(*discord.DiscordMessageComponent) error `json:"-"`
}

type ModuleModalSubmit struct {
	InteractionPolicy
	Mod    Module
	Name   string
	Handle func(*discord.DiscordModalSubmit) error `json:"-"`
}

func applicationCommandKey(c *ModuleApplicationCommand) string {
	return fmt.Sprintf("%d:%s", c.Type, c.Name)
}

type ModuleApplicationCommandBuilder struct{ command *ModuleApplicationCommand }

func NewModuleApplicationCommandBuilder(mod Module, name string) *ModuleApplicationCommandBuilder {
	return &ModuleApplicationCommandBuilder{
		command: &ModuleApplicationCommand{
			Mod:                mod,
			ApplicationCommand: &discordgo.ApplicationCommand{Name: name},
			InteractionPolicy:  InteractionPolicy{Enabled: true},
			handlers:           make(map[string]ApplicationHandler),
			autocomplete:       make(map[string]map[string]AutocompleteHandler),
		},
	}
}

func NewSlashCommand(mod Module, name string) *ModuleApplicationCommandBuilder {
	return NewModuleApplicationCommandBuilder(mod, name).Type(discordgo.ChatApplicationCommand)
}

func (b *ModuleApplicationCommandBuilder) Description(text string) *ModuleApplicationCommandBuilder {
	b.command.Description = text
	return b
}

func (b *ModuleApplicationCommandBuilder) Type(kind discordgo.ApplicationCommandType) *ModuleApplicationCommandBuilder {
	b.command.Type = kind
	return b
}

func (b *ModuleApplicationCommandBuilder) AddOption(option *discordgo.ApplicationCommandOption) *ModuleApplicationCommandBuilder {
	b.command.Options = append(b.command.Options, option)
	return b
}

func (b *ModuleApplicationCommandBuilder) DefaultMemberPermissions(mask int64) *ModuleApplicationCommandBuilder {
	b.command.DefaultMemberPermissions = &mask
	return b
}

func (b *ModuleApplicationCommandBuilder) Handle(handler ApplicationHandler) *ModuleApplicationCommandBuilder {
	b.command.Handle = handler
	return b
}

func (b *ModuleApplicationCommandBuilder) Autocomplete(option string, handler AutocompleteHandler) *ModuleApplicationCommandBuilder {
	if b.command.autocomplete[""] == nil {
		b.command.autocomplete[""] = make(map[string]AutocompleteHandler)
	}
	b.command.autocomplete[""][option] = handler
	return b
}

type SubcommandBuilder struct {
	option       *discordgo.ApplicationCommandOption
	handler      ApplicationHandler
	autocomplete map[string]AutocompleteHandler
}

func Subcommand(name, description string) *SubcommandBuilder {
	return &SubcommandBuilder{
		option: &discordgo.ApplicationCommandOption{
			Type:        discordgo.ApplicationCommandOptionSubCommand,
			Name:        name,
			Description: description,
		},
		autocomplete: make(map[string]AutocompleteHandler),
	}
}

func (b *SubcommandBuilder) AddOption(option *discordgo.ApplicationCommandOption) *SubcommandBuilder {
	b.option.Options = append(b.option.Options, option)
	return b
}

func (b *SubcommandBuilder) Handle(handler ApplicationHandler) *SubcommandBuilder {
	b.handler = handler
	return b
}

func (b *SubcommandBuilder) Autocomplete(option string, handler AutocompleteHandler) *SubcommandBuilder {
	b.autocomplete[option] = handler
	return b
}

func (b *ModuleApplicationCommandBuilder) AddSubcommand(sub *SubcommandBuilder) *ModuleApplicationCommandBuilder {
	if sub == nil {
		panic("nil subcommand")
	}
	b.command.Options = append(b.command.Options, sub.option)
	b.command.handlers[sub.option.Name] = sub.handler
	b.command.autocomplete[sub.option.Name] = sub.autocomplete
	return b
}

func (b *ModuleApplicationCommandBuilder) Group(name, description string, subs ...*SubcommandBuilder) *ModuleApplicationCommandBuilder {
	group := &discordgo.ApplicationCommandOption{
		Type:        discordgo.ApplicationCommandOptionSubCommandGroup,
		Name:        name,
		Description: description,
	}
	for _, sub := range subs {
		if sub == nil {
			panic("nil subcommand")
		}
		group.Options = append(group.Options, sub.option)
		path := name + ":" + sub.option.Name
		b.command.handlers[path] = sub.handler
		b.command.autocomplete[path] = sub.autocomplete
	}
	b.command.Options = append(b.command.Options, group)
	return b
}

func (b *ModuleApplicationCommandBuilder) Build() *ModuleApplicationCommand {
	if err := b.command.validate(); err != nil {
		panic(err)
	}
	return b.command
}

func (c *ModuleApplicationCommand) validate() error {
	if c.ApplicationCommand == nil || c.Name == "" || c.Type < discordgo.ChatApplicationCommand || c.Type > discordgo.MessageApplicationCommand {
		return fmt.Errorf("invalid application command name/type")
	}
	if err := c.InteractionPolicy.validate(); err != nil {
		return err
	}
	if c.Type != discordgo.ChatApplicationCommand && len(c.Options) > 0 {
		return fmt.Errorf("context menu commands cannot have options")
	}
	return c.validateOptions("", c.Options, 0)
}

func (c *ModuleApplicationCommand) validateOptions(path string, options []*discordgo.ApplicationCommandOption, depth int) error {
	seen := map[string]bool{}
	branches := false
	values := false
	for _, opt := range options {
		if opt == nil || opt.Name == "" || strings.Contains(opt.Name, ":") || seen[opt.Name] {
			return fmt.Errorf("invalid or duplicate option at %q", path)
		}
		seen[opt.Name] = true
		branch := opt.Type == discordgo.ApplicationCommandOptionSubCommand || opt.Type == discordgo.ApplicationCommandOptionSubCommandGroup
		if branch {
			branches = true
			if (depth == 1 &&
				opt.Type != discordgo.ApplicationCommandOptionSubCommand) || depth >= 2 {
				return fmt.Errorf("invalid subcommand nesting")
			}
			next := opt.Name
			if path != "" {
				next = path + ":" + next
			}
			if opt.Type == discordgo.ApplicationCommandOptionSubCommandGroup {
				if depth != 0 || len(opt.Options) == 0 {
					return fmt.Errorf("empty or nested group")
				}
				for _, child := range opt.Options {
					if child == nil || child.Type != discordgo.ApplicationCommandOptionSubCommand {
						return fmt.Errorf("group must contain subcommands")
					}
				}
			} else {
				for _, child := range opt.Options {
					if child != nil && (child.Type == discordgo.ApplicationCommandOptionSubCommand ||
						child.Type == discordgo.ApplicationCommandOptionSubCommandGroup) {
						return fmt.Errorf("subcommand cannot contain subcommands")
					}
				}
			}
			if err := c.validateOptions(next, opt.Options, depth+1); err != nil {
				return err
			}
		} else {
			values = true
		}
	}
	if branches {
		if values {
			return fmt.Errorf("cannot mix options and subcommands")
		}
		if (path == "" && c.Handle != nil) || c.handlers[path] != nil || len(c.autocomplete[path]) > 0 {
			return fmt.Errorf("handlers belong on leaf commands")
		}
		return nil
	}
	handler := c.Handle
	if path != "" {
		handler = c.handlers[path]
	}
	if handler == nil {
		return fmt.Errorf("missing handler for %q", path)
	}
	for name, handler := range c.autocomplete[path] {
		if handler == nil {
			return fmt.Errorf("nil autocomplete handler for %q", name)
		}
		found := false
		for _, opt := range options {
			if opt.Name != name {
				continue
			}
			found = true
			if opt.Type != discordgo.ApplicationCommandOptionString &&
				opt.Type != discordgo.ApplicationCommandOptionInteger &&
				opt.Type != discordgo.ApplicationCommandOptionNumber {
				return fmt.Errorf("invalid autocomplete option type")
			}
			if len(opt.Choices) > 0 {
				return fmt.Errorf("autocomplete cannot have static choices")
			}
			opt.Autocomplete = true
		}
		if !found {
			return fmt.Errorf("unknown autocomplete option %q", name)
		}
	}
	for _, opt := range options {
		if opt.Autocomplete && c.autocomplete[path][opt.Name] == nil {
			return fmt.Errorf("missing autocomplete handler for %q", opt.Name)
		}
	}
	return nil
}

func (p InteractionPolicy) validate() error {
	if p.Cooldown < 0 {
		return fmt.Errorf("negative cooldown")
	}
	switch p.CooldownScope {
	case 0, CooldownScopeNone, CooldownScopeUser, CooldownScopeChannel, CooldownScopeGuild:
	default:
		return fmt.Errorf("invalid cooldown scope")
	}
	return nil
}

func (b *ModuleApplicationCommandBuilder) RequireUserPermissions(value int64) *ModuleApplicationCommandBuilder {
	b.command.UserPermissions = value
	return b
}

func (b *ModuleApplicationCommandBuilder) RequireBotPermissions(value int64) *ModuleApplicationCommandBuilder {
	b.command.BotPermissions = value
	return b
}

func (b *ModuleApplicationCommandBuilder) Enabled(value bool) *ModuleApplicationCommandBuilder {
	b.command.Enabled = value
	return b
}

func (b *ModuleApplicationCommandBuilder) GuildOnly() *ModuleApplicationCommandBuilder {
	b.command.GuildOnly = true
	no := false
	b.command.DMPermission = &no
	return b
}

func (b *ModuleApplicationCommandBuilder) RequireBotOwner() *ModuleApplicationCommandBuilder {
	b.command.BotOwnerOnly = true
	return b
}

func (b *ModuleApplicationCommandBuilder) Cooldown(duration time.Duration, scope CooldownScope) *ModuleApplicationCommandBuilder {
	b.command.Cooldown = duration
	b.command.CooldownScope = scope
	return b
}
