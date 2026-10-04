package bot

import (
	"fmt"
	"strings"
	"time"

	"github.com/intrntsrfr/meido/pkg/mio/discord"
)

func routeParam(segment string) string {
	if strings.HasPrefix(segment, "{") && strings.HasSuffix(segment, "}") {
		return segment[1 : len(segment)-1]
	}
	return ""
}
func validateRoute(pattern, author string) error {
	if pattern == "" || len([]rune(pattern)) > 100 {
		return fmt.Errorf("route must contain 1–100 characters")
	}
	seen := map[string]bool{}
	for _, segment := range strings.Split(pattern, ":") {
		if segment == "" {
			return fmt.Errorf("empty route segment")
		}
		if strings.ContainsAny(segment, "{}") {
			name := routeParam(segment)
			if name == "" || strings.ContainsAny(name, "{}") || seen[name] {
				return fmt.Errorf("invalid or repeated route parameter %q", segment)
			}
			seen[name] = true
		}
	}
	if author != "" && !seen[author] {
		return fmt.Errorf("author parameter %q is not in route", author)
	}
	return nil
}
func matchRoute(pattern, id string) (discord.RouteParams, bool) {
	expected, actual := strings.Split(pattern, ":"), strings.Split(id, ":")
	if len(expected) != len(actual) {
		return nil, false
	}
	params := discord.RouteParams{}
	for i, segment := range expected {
		if actual[i] == "" {
			return nil, false
		}
		if name := routeParam(segment); name != "" {
			params[name] = actual[i]
		} else if segment != actual[i] {
			return nil, false
		}
	}
	return params, true
}
func routesOverlap(a, b string) bool {
	left, right := strings.Split(a, ":"), strings.Split(b, ":")
	if len(left) != len(right) {
		return false
	}
	for i, segment := range left {
		if routeParam(segment) == "" && routeParam(right[i]) == "" && segment != right[i] {
			return false
		}
	}
	return true
}

type ComponentBuilder struct {
	module    *ModuleBase
	component *ModuleMessageComponent
}

func (m *ModuleBase) Component(pattern string) *ComponentBuilder {
	return &ComponentBuilder{module: m, component: &ModuleMessageComponent{Name: pattern, InteractionPolicy: InteractionPolicy{Enabled: true}}}
}
func (b *ComponentBuilder) Handle(handler func(*discord.DiscordMessageComponent) error) error {
	b.component.Handle = handler
	if err := b.component.InteractionPolicy.validate(); err != nil {
		return err
	}
	return b.module.RegisterMessageComponents(b.component)
}

type ModalBuilder struct {
	module *ModuleBase
	modal  *ModuleModalSubmit
}

func (m *ModuleBase) Modal(pattern string) *ModalBuilder {
	return &ModalBuilder{module: m, modal: &ModuleModalSubmit{Name: pattern, InteractionPolicy: InteractionPolicy{Enabled: true}}}
}
func (b *ModalBuilder) Handle(handler func(*discord.DiscordModalSubmit) error) error {
	b.modal.Handle = handler
	if err := b.modal.InteractionPolicy.validate(); err != nil {
		return err
	}
	return b.module.RegisterModalSubmits(b.modal)
}

func (b *ComponentBuilder) RequireUserPermissions(value int64) *ComponentBuilder {
	b.component.UserPermissions = value
	return b
}

func (b *ComponentBuilder) RequireBotPermissions(value int64) *ComponentBuilder {
	b.component.BotPermissions = value
	return b
}

func (b *ComponentBuilder) Enabled(value bool) *ComponentBuilder {
	b.component.Enabled = value
	return b
}

func (b *ComponentBuilder) RequireAuthor(value string) *ComponentBuilder {
	b.component.AuthorParam = value
	return b
}

func (b *ComponentBuilder) GuildOnly() *ComponentBuilder { b.component.GuildOnly = true; return b }
func (b *ComponentBuilder) RequireBotOwner() *ComponentBuilder {
	b.component.BotOwnerOnly = true
	return b
}
func (b *ComponentBuilder) Cooldown(duration time.Duration, scope CooldownScope) *ComponentBuilder {
	b.component.Cooldown = duration
	b.component.CooldownScope = scope
	return b
}

func (b *ModalBuilder) RequireUserPermissions(value int64) *ModalBuilder {
	b.modal.UserPermissions = value
	return b
}

func (b *ModalBuilder) RequireBotPermissions(value int64) *ModalBuilder {
	b.modal.BotPermissions = value
	return b
}

func (b *ModalBuilder) Enabled(value bool) *ModalBuilder { b.modal.Enabled = value; return b }

func (b *ModalBuilder) RequireAuthor(value string) *ModalBuilder {
	b.modal.AuthorParam = value
	return b
}

func (b *ModalBuilder) GuildOnly() *ModalBuilder       { b.modal.GuildOnly = true; return b }
func (b *ModalBuilder) RequireBotOwner() *ModalBuilder { b.modal.BotOwnerOnly = true; return b }
func (b *ModalBuilder) Cooldown(duration time.Duration, scope CooldownScope) *ModalBuilder {
	b.modal.Cooldown = duration
	b.modal.CooldownScope = scope
	return b
}
