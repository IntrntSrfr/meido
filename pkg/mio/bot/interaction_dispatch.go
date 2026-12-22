package bot

import (
	"errors"
	"fmt"
	"strings"

	"github.com/bwmarrin/discordgo"
	"github.com/intrntsrfr/meido/pkg/mio"
	"github.com/intrntsrfr/meido/pkg/mio/discord"
)

// UserError is safe to display to the invoking user. Other errors are logged only.
type UserError string

func (e UserError) Error() string { return string(e) }

func handleInteractionError(logger mio.Logger, it *discord.DiscordInteraction, err error) {
	if err == nil {
		return
	}
	text := "Something went wrong. Please try again."
	var userError UserError
	if errors.As(err, &userError) {
		text = string(userError)
		if it.ResponseState() != discord.ResponseUnacknowledged && it.ResponseState() != discord.ResponseDeferredMessage {
			logger.Warn("Interaction failed after acknowledgement", "interactionID", it.ID(), "error", err)
		}
	} else {
		logger.Error("Interaction failed", "interactionID", it.ID(), "error", err)
	}
	var responseErr error
	if it.Interaction.Type == discordgo.InteractionApplicationCommandAutocomplete {
		if it.ResponseState() == discord.ResponseUnacknowledged {
			data := &discordgo.InteractionResponseData{
				Choices: []*discordgo.ApplicationCommandOptionChoice{},
			}
			responseErr = it.RespondComplex(data, discordgo.InteractionApplicationCommandAutocompleteResult)
		}
	} else {
		switch it.ResponseState() {
		case discord.ResponseUnacknowledged:
			responseErr = it.RespondEphemeral(text)
		case discord.ResponseDeferredMessage:
			responseErr = it.EditResponse(text)
		}
	}
	if responseErr != nil {
		logger.Error("Could not report interaction failure", "interactionID", it.ID(), "error", responseErr)
	}
}

func hasPermissions(actual, required int64) bool {
	return actual&discordgo.PermissionAdministrator != 0 || actual&required == required
}

func (m *ModuleBase) checkInteraction(p InteractionPolicy, it *discord.DiscordInteraction, params discord.RouteParams) error {
	if !p.Enabled {
		return UserError("This interaction is disabled.")
	}
	if it.IsDM() && (!m.allowDMs || p.GuildOnly) {
		return UserError("This interaction is only available in a server.")
	}
	if p.BotOwnerOnly && !m.Bot.IsOwner(it.AuthorID()) {
		return UserError("This interaction is owner only.")
	}
	if p.AuthorParam != "" && (it.AuthorID() == "" || params[p.AuthorParam] != it.AuthorID()) {
		return UserError("This interaction belongs to another user.")
	}
	if p.UserPermissions != 0 && (it.IsDM() || it.Interaction.Member == nil ||
		!hasPermissions(it.Interaction.Member.Permissions, p.UserPermissions)) {
		return UserError("You do not have permission to do that.")
	}
	if !hasPermissions(it.Interaction.AppPermissions, p.BotPermissions) {
		return UserError("I do not have the required permissions.")
	}
	return nil
}

func (m *ModuleBase) acquireInteraction(p InteractionPolicy, it *discord.DiscordInteraction, path string) error {
	var scopeID string
	switch p.CooldownScope {
	case CooldownScopeUser:
		scopeID = it.AuthorID()
	case CooldownScopeChannel:
		scopeID = it.ChannelID()
	case CooldownScopeGuild:
		scopeID = it.GuildID()
		if scopeID == "" {
			scopeID = it.ChannelID()
		}
	default:
		return nil
	}
	key := fmt.Sprintf("interaction:%q:%d:%q:%d:%q", m.Name(), it.Interaction.Type, path, p.CooldownScope, scopeID)
	if remaining, ok := m.Bot.Cooldowns.TryAcquire(key, p.Cooldown); !ok {
		return UserError(fmt.Sprintf("This interaction is on cooldown for another %.1f seconds.", remaining.Seconds()))
	}
	return nil
}

// HandleInteraction claims a matching interaction, including disabled handlers.
// Registration must finish before dispatch starts.
func (m *ModuleBase) HandleInteraction(it *discord.DiscordInteraction) bool {
	switch it.Interaction.Type {
	case discordgo.InteractionApplicationCommand, discordgo.InteractionApplicationCommandAutocomplete:
		data := it.Interaction.ApplicationCommandData()
		for _, cmd := range m.applicationCommands {
			if cmd.Name != data.Name || cmd.Type != data.CommandType {
				continue
			}
			typed := &discord.DiscordApplicationCommand{DiscordInteraction: it, Data: data}
			go m.runApplicationCommand(cmd, typed)
			return true
		}
	case discordgo.InteractionMessageComponent:
		data := it.Interaction.MessageComponentData()
		for _, cmd := range m.messageComponents {
			if params, ok := matchRoute(cmd.Name, data.CustomID); ok {
				go m.runMessageComponent(cmd, &discord.DiscordMessageComponent{DiscordInteraction: it, Data: data, RouteParams: params})
				return true
			}
		}
	case discordgo.InteractionModalSubmit:
		data := it.Interaction.ModalSubmitData()
		for _, cmd := range m.modalSubmits {
			if params, ok := matchRoute(cmd.Name, data.CustomID); ok {
				go m.runModalSubmit(cmd, &discord.DiscordModalSubmit{DiscordInteraction: it, Data: data, RouteParams: params})
				return true
			}
		}
	}
	return false
}

func (m *ModuleBase) runApplicationCommand(c *ModuleApplicationCommand, it *discord.DiscordApplicationCommand) {
	defer func() {
		if r := recover(); r != nil {
			m.Bot.Emit(&ApplicationCommandPanicked{c, it, r})
			handleInteractionError(m.Logger, it.DiscordInteraction, fmt.Errorf("handler panic: %v", r))
		}
	}()
	c.enabledMu.Lock()
	policy := c.InteractionPolicy
	c.enabledMu.Unlock()

	if err := m.checkInteraction(policy, it.DiscordInteraction, nil); err != nil {
		handleInteractionError(m.Logger, it.DiscordInteraction, err)
		return
	}
	path := strings.TrimPrefix(it.CommandPath(), it.Name())
	path = strings.TrimPrefix(path, ":")
	if it.Interaction.Type == discordgo.InteractionApplicationCommandAutocomplete {
		auto := &discord.DiscordAutocomplete{DiscordApplicationCommand: it}
		var handler AutocompleteHandler
		if opt := auto.FocusedOption(); opt != nil {
			handler = c.autocomplete[path][opt.Name]
		}
		var err error
		if handler == nil {
			err = auto.Suggest()
		} else {
			err = handler(auto)
		}
		handleInteractionError(m.Logger, it.DiscordInteraction, err)
		return
	}
	handler := c.Handle
	if path != "" {
		handler = c.handlers[path]
	}
	if handler == nil {
		handleInteractionError(m.Logger, it.DiscordInteraction, UserError("This command is no longer available."))
		return
	}
	if err := m.acquireInteraction(policy, it.DiscordInteraction, fmt.Sprintf("%d:%s", c.Type, it.CommandPath())); err != nil {
		handleInteractionError(m.Logger, it.DiscordInteraction, err)
		return
	}
	m.Bot.Emit(&ApplicationCommandRan{c, it})
	handleInteractionError(m.Logger, it.DiscordInteraction, handler(it))
}

func (m *ModuleBase) runMessageComponent(c *ModuleMessageComponent, it *discord.DiscordMessageComponent) {
	defer func() {
		if r := recover(); r != nil {
			m.Bot.Emit(&MessageComponentPanicked{c, it, r})
			handleInteractionError(m.Logger, it.DiscordInteraction, fmt.Errorf("handler panic: %v", r))
		}
	}()
	if err := m.checkInteraction(c.InteractionPolicy, it.DiscordInteraction, it.RouteParams); err != nil {
		handleInteractionError(m.Logger, it.DiscordInteraction, err)
		return
	}
	if err := m.acquireInteraction(c.InteractionPolicy, it.DiscordInteraction, c.Name); err != nil {
		handleInteractionError(m.Logger, it.DiscordInteraction, err)
		return
	}
	m.Bot.Emit(&MessageComponentRan{c, it})
	handleInteractionError(m.Logger, it.DiscordInteraction, c.Handle(it))
}

func (m *ModuleBase) runModalSubmit(c *ModuleModalSubmit, it *discord.DiscordModalSubmit) {
	defer func() {
		if r := recover(); r != nil {
			m.Bot.Emit(&ModalSubmitPanicked{c, it, r})
			handleInteractionError(m.Logger, it.DiscordInteraction, fmt.Errorf("handler panic: %v", r))
		}
	}()
	if err := m.checkInteraction(c.InteractionPolicy, it.DiscordInteraction, it.RouteParams); err != nil {
		handleInteractionError(m.Logger, it.DiscordInteraction, err)
		return
	}
	if err := m.acquireInteraction(c.InteractionPolicy, it.DiscordInteraction, c.Name); err != nil {
		handleInteractionError(m.Logger, it.DiscordInteraction, err)
		return
	}
	m.Bot.Emit(&ModalSubmitRan{c, it})
	handleInteractionError(m.Logger, it.DiscordInteraction, c.Handle(it))
}

// ValidateInteractions catches conflicting registrations before opening the gateway.
func (m *ModuleManager) ValidateInteractions() error {
	commands := map[string]bool{}
	var components, modals []string
	for _, mod := range m.Modules {
		for _, cmd := range mod.ApplicationCommands() {
			if cmd == nil {
				return fmt.Errorf("nil application command")
			}
			if err := cmd.validate(); err != nil {
				return fmt.Errorf("module %s: %w", mod.Name(), err)
			}
			key := applicationCommandKey(cmd)
			if commands[key] {
				return fmt.Errorf("duplicate application command %s", key)
			}
			commands[key] = true
		}
		for _, route := range mod.MessageComponents() {
			if route == nil || route.Handle == nil {
				return fmt.Errorf("missing component handler")
			}
			if err := validateRoute(route.Name, route.AuthorParam); err != nil {
				return err
			}
			if err := route.InteractionPolicy.validate(); err != nil {
				return err
			}
			for _, existing := range components {
				if routesOverlap(existing, route.Name) {
					return fmt.Errorf("overlapping component routes %q and %q", existing, route.Name)
				}
			}
			components = append(components, route.Name)
		}
		for _, route := range mod.ModalSubmits() {
			if route == nil || route.Handle == nil {
				return fmt.Errorf("missing modal handler")
			}
			if err := validateRoute(route.Name, route.AuthorParam); err != nil {
				return err
			}
			if err := route.InteractionPolicy.validate(); err != nil {
				return err
			}
			for _, existing := range modals {
				if routesOverlap(existing, route.Name) {
					return fmt.Errorf("overlapping modal routes %q and %q", existing, route.Name)
				}
			}
			modals = append(modals, route.Name)
		}
	}
	return nil
}
