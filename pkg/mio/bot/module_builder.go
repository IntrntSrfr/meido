package bot

import (
	"time"

	"github.com/intrntsrfr/meido/pkg/mio/discord"
)

type ModuleCommandBuilder struct {
	cmd *ModuleCommand
}

func NewModuleCommandBuilder(mod Module, name string) *ModuleCommandBuilder {
	return &ModuleCommandBuilder{
		cmd: &ModuleCommand{
			Mod:              mod,
			Name:             name,
			Triggers:         make([]string, 0),
			CooldownScope:    CooldownScopeNone,
			RequiresUserType: UserTypeAny,
			Enabled:          true,
		},
	}
}

func (b *ModuleCommandBuilder) Description(text string) *ModuleCommandBuilder {
	b.cmd.Description = text
	return b
}

func (b *ModuleCommandBuilder) Triggers(trigs ...string) *ModuleCommandBuilder {
	b.cmd.Triggers = trigs
	return b
}

func (b *ModuleCommandBuilder) Usage(text string) *ModuleCommandBuilder {
	b.cmd.Usage = text
	return b
}

func (b *ModuleCommandBuilder) Cooldown(duration time.Duration, scope CooldownScope) *ModuleCommandBuilder {
	b.cmd.Cooldown = duration
	b.cmd.CooldownScope = scope
	return b
}

func (b *ModuleCommandBuilder) RequiredPerms(perms int64) *ModuleCommandBuilder {
	b.cmd.RequiredPerms = perms
	return b
}

func (b *ModuleCommandBuilder) RequiresBotOwner() *ModuleCommandBuilder {
	b.cmd.RequiresUserType = UserTypeBotOwner
	return b
}

func (b *ModuleCommandBuilder) CheckBotPerms() *ModuleCommandBuilder {
	b.cmd.CheckBotPerms = true
	return b
}

func (b *ModuleCommandBuilder) AllowedTypes(msgType discord.MessageType) *ModuleCommandBuilder {
	b.cmd.AllowedTypes = msgType
	return b
}

func (b *ModuleCommandBuilder) AllowDMs() *ModuleCommandBuilder {
	b.cmd.AllowDMs = true
	return b
}

func (b *ModuleCommandBuilder) Execute(exec func(*discord.DiscordMessage)) *ModuleCommandBuilder {
	b.cmd.Execute = exec
	return b
}

func (b *ModuleCommandBuilder) Build() *ModuleCommand {
	if b.cmd.AllowedTypes == 0 {
		panic("allowed types cannot be 0")
	}
	if b.cmd.Execute == nil {
		panic("missing execute")
	}
	return b.cmd
}

type ModulePassiveBuilder struct {
	pas *ModulePassive
}

func NewModulePassiveBuilder(mod Module, name string) *ModulePassiveBuilder {
	return &ModulePassiveBuilder{
		pas: &ModulePassive{
			Mod:     mod,
			Name:    name,
			Enabled: true,
		},
	}
}

func (b *ModulePassiveBuilder) Description(text string) *ModulePassiveBuilder {
	b.pas.Description = text
	return b
}

func (b *ModulePassiveBuilder) AllowedTypes(msgType discord.MessageType) *ModulePassiveBuilder {
	b.pas.AllowedTypes = msgType
	return b
}

func (b *ModulePassiveBuilder) Execute(exec func(*discord.DiscordMessage)) *ModulePassiveBuilder {
	b.pas.Execute = exec
	return b
}

func (b *ModulePassiveBuilder) Build() *ModulePassive {
	if b.pas.AllowedTypes == 0 {
		panic("allowed types cannot be 0")
	}
	if b.pas.Execute == nil {
		panic("missing execute")
	}
	return b.pas
}
