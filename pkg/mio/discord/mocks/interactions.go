package mocks

import (
	"context"
	"net/http"

	"github.com/bwmarrin/discordgo"
)

// InteractionCall records the payload supplied to the mock. Treat payloads as immutable.
type InteractionCall struct {
	Interaction *discordgo.Interaction
	Response    *discordgo.InteractionResponse
	Edit        *discordgo.WebhookEdit
	Followup    *discordgo.WebhookParams
	Wait        bool
	Context     context.Context
}

func (s *DiscordSessionMock) SetResponseError(err error) {
	s.responsesMu.Lock()
	defer s.responsesMu.Unlock()
	s.responseError = err
}
func (s *DiscordSessionMock) InteractionCalls() []InteractionCall {
	s.responsesMu.Lock()
	defer s.responsesMu.Unlock()
	return append([]InteractionCall(nil), s.responses...)
}
func (s *DiscordSessionMock) recordInteraction(call InteractionCall, options []discordgo.RequestOption) error {
	req, _ := http.NewRequest(http.MethodPost, "https://example.invalid", nil)
	cfg := &discordgo.RequestConfig{Request: req}
	for _, option := range options {
		option(cfg)
	}
	call.Context = cfg.Request.Context()
	s.responsesMu.Lock()
	defer s.responsesMu.Unlock()
	s.responses = append(s.responses, call)
	if err := call.Context.Err(); err != nil {
		return err
	}
	return s.responseError
}
func (s *DiscordSessionMock) InteractionRespond(it *discordgo.Interaction, data *discordgo.InteractionResponse, options ...discordgo.RequestOption) error {
	return s.recordInteraction(InteractionCall{Interaction: it, Response: data}, options)
}
func (s *DiscordSessionMock) InteractionResponseEdit(it *discordgo.Interaction, data *discordgo.WebhookEdit, options ...discordgo.RequestOption) (*discordgo.Message, error) {
	if err := s.recordInteraction(InteractionCall{Interaction: it, Edit: data}, options); err != nil {
		return nil, err
	}
	msg := &discordgo.Message{ID: "response"}
	if data.Content != nil {
		msg.Content = *data.Content
	}
	return msg, nil
}
func (s *DiscordSessionMock) FollowupMessageCreate(it *discordgo.Interaction, wait bool, data *discordgo.WebhookParams, options ...discordgo.RequestOption) (*discordgo.Message, error) {
	if err := s.recordInteraction(InteractionCall{Interaction: it, Followup: data, Wait: wait}, options); err != nil {
		return nil, err
	}
	return &discordgo.Message{ID: "followup", Content: data.Content}, nil
}
