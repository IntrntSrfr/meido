package discord

import (
	"context"
	"errors"
	"io"
	"sync"
	"time"

	"github.com/bwmarrin/discordgo"
)

var (
	ErrAlreadyResponded = errors.New("interaction already acknowledged")
	ErrInvalidResponse  = errors.New("response is not valid for this interaction or response state")
)

// ResponseState describes the successfully completed response operation.
type ResponseState uint8

const (
	ResponseUnacknowledged ResponseState = iota
	ResponseMessage
	ResponseDeferredMessage
	ResponseDeferredUpdate
	ResponseModal
	ResponseAutocomplete
)

// DiscordInteraction must not be copied after use. Typed interactions share this pointer.
type DiscordInteraction struct {
	Sess         DiscordSession `json:"-"`
	Discord      *Discord       `json:"-"`
	Interaction  *discordgo.Interaction
	TimeReceived time.Time
	Shard        int
	mu           sync.Mutex
	state        ResponseState
	ctx          context.Context
}

func (it *DiscordInteraction) ID() string        { return it.Interaction.ID }
func (it *DiscordInteraction) ChannelID() string { return it.Interaction.ChannelID }
func (it *DiscordInteraction) GuildID() string   { return it.Interaction.GuildID }
func (it *DiscordInteraction) IsDM() bool        { return it.GuildID() == "" }
func (it *DiscordInteraction) AuthorID() string {
	if it.Interaction.Member != nil && it.Interaction.Member.User != nil {
		return it.Interaction.Member.User.ID
	}
	if it.Interaction.User != nil {
		return it.Interaction.User.ID
	}
	return ""
}

// WithContext sets the execution context and returns the same interaction.
func (it *DiscordInteraction) WithContext(ctx context.Context) *DiscordInteraction {
	it.mu.Lock()
	defer it.mu.Unlock()
	it.ctx = ctx
	return it
}
func (it *DiscordInteraction) Context() context.Context {
	it.mu.Lock()
	defer it.mu.Unlock()
	return it.contextLocked()
}
func (it *DiscordInteraction) contextLocked() context.Context {
	if it.ctx == nil {
		return context.Background()
	}
	return it.ctx
}
func (it *DiscordInteraction) ResponseState() ResponseState {
	it.mu.Lock()
	defer it.mu.Unlock()
	return it.state
}

// RespondComplex sends an initial callback. All helpers share acknowledgement state.
func (it *DiscordInteraction) RespondComplex(data *discordgo.InteractionResponseData, kind discordgo.InteractionResponseType) error {
	it.mu.Lock()
	defer it.mu.Unlock()
	if it.state != ResponseUnacknowledged {
		return ErrAlreadyResponded
	}
	t := it.Interaction.Type
	ordinary := t == discordgo.InteractionApplicationCommand || t == discordgo.InteractionMessageComponent || t == discordgo.InteractionModalSubmit
	state := ResponseMessage
	switch kind {
	case discordgo.InteractionResponseChannelMessageWithSource:
		if !ordinary || data == nil {
			return ErrInvalidResponse
		}
	case discordgo.InteractionResponseDeferredChannelMessageWithSource:
		if !ordinary {
			return ErrInvalidResponse
		}
		state = ResponseDeferredMessage
	case discordgo.InteractionResponseUpdateMessage, discordgo.InteractionResponseDeferredMessageUpdate:
		if t != discordgo.InteractionMessageComponent && !(t == discordgo.InteractionModalSubmit && it.Interaction.Message != nil) {
			return ErrInvalidResponse
		}
		if kind == discordgo.InteractionResponseDeferredMessageUpdate {
			state = ResponseDeferredUpdate
		} else if data == nil {
			return ErrInvalidResponse
		}
	case discordgo.InteractionResponseModal:
		if (t != discordgo.InteractionApplicationCommand && t != discordgo.InteractionMessageComponent) || data == nil {
			return ErrInvalidResponse
		}
		state = ResponseModal
	case discordgo.InteractionApplicationCommandAutocompleteResult:
		if t != discordgo.InteractionApplicationCommandAutocomplete || data == nil || len(data.Choices) > 25 {
			return ErrInvalidResponse
		}
		state = ResponseAutocomplete
	default:
		return ErrInvalidResponse
	}
	if err := it.Sess.InteractionRespond(it.Interaction, &discordgo.InteractionResponse{Type: kind, Data: data}, discordgo.WithContext(it.contextLocked())); err != nil {
		return err
	}
	it.state = state
	return nil
}
func (it *DiscordInteraction) Respond(text string) error {
	return it.RespondComplex(&discordgo.InteractionResponseData{Content: text}, discordgo.InteractionResponseChannelMessageWithSource)
}
func (it *DiscordInteraction) RespondEphemeral(text string) error {
	return it.RespondComplex(&discordgo.InteractionResponseData{Content: text, Flags: discordgo.MessageFlagsEphemeral}, discordgo.InteractionResponseChannelMessageWithSource)
}
func (it *DiscordInteraction) RespondEmbed(embed *discordgo.MessageEmbed) error {
	return it.RespondComplex(&discordgo.InteractionResponseData{Embeds: []*discordgo.MessageEmbed{embed}}, discordgo.InteractionResponseChannelMessageWithSource)
}
func (it *DiscordInteraction) RespondFile(text, name string, reader io.Reader) error {
	return it.RespondComplex(&discordgo.InteractionResponseData{Content: text, Files: []*discordgo.File{{Name: name, Reader: reader}}}, discordgo.InteractionResponseChannelMessageWithSource)
}
func (it *DiscordInteraction) Defer() error {
	return it.RespondComplex(nil, discordgo.InteractionResponseDeferredChannelMessageWithSource)
}
func (it *DiscordInteraction) DeferEphemeral() error {
	return it.RespondComplex(&discordgo.InteractionResponseData{Flags: discordgo.MessageFlagsEphemeral}, discordgo.InteractionResponseDeferredChannelMessageWithSource)
}
func (it *DiscordInteraction) DeferUpdate() error {
	return it.RespondComplex(nil, discordgo.InteractionResponseDeferredMessageUpdate)
}
func (it *DiscordInteraction) UpdateMessage(text string) error {
	return it.UpdateMessageComplex(&discordgo.InteractionResponseData{Content: text})
}
func (it *DiscordInteraction) UpdateMessageComplex(data *discordgo.InteractionResponseData) error {
	return it.RespondComplex(data, discordgo.InteractionResponseUpdateMessage)
}
func (it *DiscordInteraction) OpenModal(data *discordgo.InteractionResponseData) error {
	return it.RespondComplex(data, discordgo.InteractionResponseModal)
}
func (it *DiscordInteraction) EditResponse(text string) error {
	_, err := it.EditResponseComplex(&discordgo.WebhookEdit{Content: &text})
	return err
}
func (it *DiscordInteraction) EditResponseComplex(data *discordgo.WebhookEdit) (*discordgo.Message, error) {
	it.mu.Lock()
	defer it.mu.Unlock()
	if data == nil || !it.hasResponseMessage() {
		return nil, ErrInvalidResponse
	}
	msg, err := it.Sess.InteractionResponseEdit(it.Interaction, data, discordgo.WithContext(it.contextLocked()))
	if err == nil {
		it.state = ResponseMessage
	}
	return msg, err
}
func (it *DiscordInteraction) Followup(text string) error {
	_, err := it.FollowupComplex(&discordgo.WebhookParams{Content: text})
	return err
}
func (it *DiscordInteraction) FollowupComplex(data *discordgo.WebhookParams) (*discordgo.Message, error) {
	it.mu.Lock()
	defer it.mu.Unlock()
	if data == nil || !it.hasResponseMessage() {
		return nil, ErrInvalidResponse
	}
	msg, err := it.Sess.FollowupMessageCreate(it.Interaction, true, data, discordgo.WithContext(it.contextLocked()))
	// The first follow-up after a deferred message completes that response.
	if err == nil && it.state == ResponseDeferredMessage {
		it.state = ResponseMessage
	}
	return msg, err
}
func (it *DiscordInteraction) hasResponseMessage() bool {
	return it.state == ResponseMessage || it.state == ResponseDeferredMessage || it.state == ResponseDeferredUpdate
}
