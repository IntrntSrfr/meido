package discord

import (
	"fmt"
	"math"
	"strconv"
	"strings"

	"github.com/bwmarrin/discordgo"
)

type DiscordApplicationCommand struct {
	*DiscordInteraction
	Data discordgo.ApplicationCommandInteractionData
}

func (d *DiscordApplicationCommand) Name() string { return d.Data.Name }

// CommandPath includes the command name and selected group/subcommand names.
func (d *DiscordApplicationCommand) CommandPath() string {
	path, _ := selectedOptions(d.Data)
	return strings.Join(path, ":")
}

func selectedOptions(data discordgo.ApplicationCommandInteractionData) ([]string, []*discordgo.ApplicationCommandInteractionDataOption) {
	path := []string{data.Name}
	options := data.Options
	for len(options) == 1 && options[0] != nil &&
		(options[0].Type == discordgo.ApplicationCommandOptionSubCommand ||
			options[0].Type == discordgo.ApplicationCommandOptionSubCommandGroup) {
		path = append(path, options[0].Name)
		options = options[0].Options
	}
	return path, options
}

// Option returns a raw option local to the selected leaf command.
func (d *DiscordApplicationCommand) Option(name string) (*discordgo.ApplicationCommandInteractionDataOption, bool) {
	_, options := selectedOptions(d.Data)
	for _, option := range options {
		if option != nil && option.Name == name {
			return option, true
		}
	}
	return nil, false
}

func (d *DiscordApplicationCommand) HasOption(name string) bool { _, ok := d.Option(name); return ok }

func (d *DiscordApplicationCommand) optionValue(name string, kind discordgo.ApplicationCommandOptionType) (any, error) {
	opt, ok := d.Option(name)
	if !ok {
		return nil, fmt.Errorf("missing option %q", name)
	}
	if opt.Type != kind {
		return nil, fmt.Errorf("option %q: expected type %d, got %d", name, kind, opt.Type)
	}
	return opt.Value, nil
}

func optionAs[T any](d *DiscordApplicationCommand, name string, kind discordgo.ApplicationCommandOptionType) (T, error) {
	var zero T
	value, err := d.optionValue(name, kind)
	if err != nil {
		return zero, err
	}
	typed, ok := value.(T)
	if !ok {
		return zero, fmt.Errorf("option %q: invalid value", name)
	}
	return typed, nil
}

func (d *DiscordApplicationCommand) OptionString(name string) (string, error) {
	return optionAs[string](d, name, discordgo.ApplicationCommandOptionString)
}

func (d *DiscordApplicationCommand) OptionBool(name string) (bool, error) {
	return optionAs[bool](d, name, discordgo.ApplicationCommandOptionBoolean)
}

func (d *DiscordApplicationCommand) OptionNumber(name string) (float64, error) {
	return optionAs[float64](d, name, discordgo.ApplicationCommandOptionNumber)
}

func (d *DiscordApplicationCommand) OptionInt(name string) (int64, error) {
	value, err := d.optionValue(name, discordgo.ApplicationCommandOptionInteger)
	if err != nil {
		return 0, err
	}
	switch v := value.(type) {
	case int64:
		return v, nil
	case int:
		return int64(v), nil
	case float64:
		if !math.IsNaN(v) && v >= -1<<63 && v < 1<<63 && math.Trunc(v) == v {
			return int64(v), nil
		}
	}
	return 0, fmt.Errorf("option %q: invalid integer", name)
}

func resolvedEntity[T any](
	d *DiscordApplicationCommand,
	name string,
	kind discordgo.ApplicationCommandOptionType,
	entities map[string]*T,
) (*T, error) {
	id, err := optionAs[string](d, name, kind)
	if err != nil {
		return nil, err
	}
	if entity := entities[id]; entity != nil {
		return entity, nil
	}
	return nil, fmt.Errorf("option %q: entity %q is not resolved", name, id)
}

func (d *DiscordApplicationCommand) resolved() *discordgo.ApplicationCommandInteractionDataResolved {
	if d.Data.Resolved == nil {
		return &discordgo.ApplicationCommandInteractionDataResolved{}
	}
	return d.Data.Resolved
}

func (d *DiscordApplicationCommand) OptionUser(name string) (*discordgo.User, error) {
	return resolvedEntity(d, name, discordgo.ApplicationCommandOptionUser, d.resolved().Users)
}

// OptionMember combines the resolved user and partial guild member without a REST call.
func (d *DiscordApplicationCommand) OptionMember(name string) (*discordgo.Member, error) {
	user, err := d.OptionUser(name)
	if err != nil {
		return nil, err
	}
	member := d.resolved().Members[user.ID]
	if member == nil {
		return nil, fmt.Errorf("option %q: member %q is not resolved", name, user.ID)
	}
	result := *member
	result.User = user
	if d.DiscordInteraction != nil && d.Interaction != nil {
		result.GuildID = d.GuildID()
	}
	return &result, nil
}

func (d *DiscordApplicationCommand) OptionRole(name string) (*discordgo.Role, error) {
	return resolvedEntity(d, name, discordgo.ApplicationCommandOptionRole, d.resolved().Roles)
}

func (d *DiscordApplicationCommand) OptionChannel(name string) (*discordgo.Channel, error) {
	return resolvedEntity(d, name, discordgo.ApplicationCommandOptionChannel, d.resolved().Channels)
}

func (d *DiscordApplicationCommand) OptionAttachment(name string) (*discordgo.MessageAttachment, error) {
	return resolvedEntity(d, name, discordgo.ApplicationCommandOptionAttachment, d.resolved().Attachments)
}

// RouteParams contains the named segments matched by a component or modal route.
type RouteParams map[string]string

func (p RouteParams) Param(name string) string { return p[name] }

func (p RouteParams) ParamInt(name string) (int, error) {
	value, ok := p[name]
	if !ok {
		return 0, fmt.Errorf("missing route parameter %q", name)
	}
	n, err := strconv.Atoi(value)
	if err != nil {
		return 0, fmt.Errorf("route parameter %q: %w", name, err)
	}
	return n, nil
}

type DiscordMessageComponent struct {
	*DiscordInteraction
	RouteParams
	Data discordgo.MessageComponentInteractionData
}

type DiscordModalSubmit struct {
	*DiscordInteraction
	RouteParams
	Data discordgo.ModalSubmitInteractionData
}

func (d *DiscordModalSubmit) Text(fieldID string) (string, error) {
	for _, component := range d.Data.Components {
		var children []discordgo.MessageComponent
		switch row := component.(type) {
		case discordgo.ActionsRow:
			children = row.Components
		case *discordgo.ActionsRow:
			if row != nil {
				children = row.Components
			}
		default:
			return "", fmt.Errorf("modal field %q: expected an action row", fieldID)
		}
		for _, child := range children {
			var input *discordgo.TextInput
			switch value := child.(type) {
			case discordgo.TextInput:
				input = &value
			case *discordgo.TextInput:
				input = value
			default:
				return "", fmt.Errorf("modal field %q: expected a text input", fieldID)
			}
			if input != nil && input.CustomID == fieldID {
				return input.Value, nil
			}
		}
	}
	return "", fmt.Errorf("missing modal field %q", fieldID)
}

func (d *DiscordModalSubmit) RequiredText(fieldID string) (string, error) {
	value, err := d.Text(fieldID)
	if err != nil {
		return "", err
	}
	if strings.TrimSpace(value) == "" {
		return "", fmt.Errorf("modal field %q is required", fieldID)
	}
	return value, nil
}

type DiscordAutocomplete struct{ *DiscordApplicationCommand }

func (d *DiscordAutocomplete) FocusedOption() *discordgo.ApplicationCommandInteractionDataOption {
	_, options := selectedOptions(d.Data)
	for _, opt := range options {
		if opt != nil && opt.Focused {
			return opt
		}
	}
	return nil
}

func (d *DiscordAutocomplete) FocusedValue() string {
	if opt := d.FocusedOption(); opt != nil {
		return fmt.Sprint(opt.Value)
	}
	return ""
}

func (d *DiscordAutocomplete) Suggest(choices ...*discordgo.ApplicationCommandOptionChoice) error {
	if len(choices) > 25 {
		choices = choices[:25]
	}
	if choices == nil {
		choices = []*discordgo.ApplicationCommandOptionChoice{}
	}
	return d.RespondComplex(&discordgo.InteractionResponseData{Choices: choices}, discordgo.InteractionApplicationCommandAutocompleteResult)
}

func (d *DiscordAutocomplete) SuggestStrings(values ...string) error {
	if len(values) > 25 {
		values = values[:25]
	}
	choices := make([]*discordgo.ApplicationCommandOptionChoice, len(values))
	for i, value := range values {
		choices[i] = &discordgo.ApplicationCommandOptionChoice{
			Name:  value,
			Value: value,
		}
	}
	return d.Suggest(choices...)
}
