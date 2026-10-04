package discord

import (
	"context"
	"errors"
	"io"
	"strings"
	"sync"
	"testing"

	"github.com/bwmarrin/discordgo"
	"github.com/intrntsrfr/meido/pkg/mio/discord/mocks"
	"github.com/stretchr/testify/require"
)

func responseFixture(kind discordgo.InteractionType) (*DiscordInteraction, *mocks.DiscordSessionMock) {
	s := mocks.NewDiscordSession("", 1)
	return &DiscordInteraction{Sess: s, Interaction: &discordgo.Interaction{Type: kind}}, s
}
func TestInteractionResponseLifecycle(t *testing.T) {
	it, s := responseFixture(discordgo.InteractionApplicationCommand)
	require.ErrorIs(t, it.EditResponse("too early"), ErrInvalidResponse)
	require.NoError(t, it.DeferEphemeral())
	require.Equal(t, ResponseDeferredMessage, it.ResponseState())
	require.ErrorIs(t, it.Respond("twice"), ErrAlreadyResponded)
	require.NoError(t, it.EditResponse("done"))
	require.Equal(t, ResponseMessage, it.ResponseState())
	require.NoError(t, it.Followup("extra"))
	calls := s.InteractionCalls()
	require.Len(t, calls, 3)
	require.Equal(t, discordgo.MessageFlagsEphemeral, calls[0].Response.Data.Flags)
	require.Equal(t, discordgo.InteractionResponseDeferredChannelMessageWithSource, calls[0].Response.Type)
	require.Equal(t, "done", *calls[1].Edit.Content)
	require.Equal(t, "extra", calls[2].Followup.Content)
	require.True(t, calls[2].Wait)
}
func TestInteractionResponseTypes(t *testing.T) {
	it, _ := responseFixture(discordgo.InteractionApplicationCommand)
	require.ErrorIs(t, it.UpdateMessage("bad"), ErrInvalidResponse)
	require.ErrorIs(t, it.DeferUpdate(), ErrInvalidResponse)
	require.NoError(t, it.OpenModal(&discordgo.InteractionResponseData{CustomID: "form", Title: "Form"}))
	require.ErrorIs(t, it.Followup("bad"), ErrInvalidResponse)
	modal, _ := responseFixture(discordgo.InteractionModalSubmit)
	require.ErrorIs(t, modal.OpenModal(&discordgo.InteractionResponseData{}), ErrInvalidResponse)
	require.ErrorIs(t, modal.DeferUpdate(), ErrInvalidResponse)
	modal.Interaction.Message = &discordgo.Message{}
	require.NoError(t, modal.DeferUpdate())
	component, s := responseFixture(discordgo.InteractionMessageComponent)
	require.NoError(t, component.UpdateMessageComplex(&discordgo.InteractionResponseData{Content: "next"}))
	require.Equal(t, discordgo.InteractionResponseUpdateMessage, s.InteractionCalls()[0].Response.Type)
	auto, _ := responseFixture(discordgo.InteractionApplicationCommandAutocomplete)
	require.ErrorIs(t, auto.Defer(), ErrInvalidResponse)
}
func TestInteractionResponseFailureAndContext(t *testing.T) {
	it, s := responseFixture(discordgo.InteractionApplicationCommand)
	failure := errors.New("transport")
	s.SetResponseError(failure)
	require.ErrorIs(t, it.Respond("first"), failure)
	require.Equal(t, ResponseUnacknowledged, it.ResponseState())
	s.SetResponseError(nil)
	ctx, cancel := context.WithCancel(context.Background())
	it.WithContext(ctx)
	require.NoError(t, it.Respond("second"))
	require.Equal(t, ctx, s.InteractionCalls()[1].Context)
	cancel()
	require.ErrorIs(t, it.EditResponse("cancelled"), context.Canceled)
	require.Equal(t, ResponseMessage, it.ResponseState())
}
func TestInteractionConcurrentAcknowledgement(t *testing.T) {
	it, s := responseFixture(discordgo.InteractionApplicationCommand)
	var wg sync.WaitGroup
	results := make(chan error, 16)
	for i := 0; i < 16; i++ {
		wg.Add(1)
		go func() { defer wg.Done(); results <- it.Respond("hello") }()
	}
	wg.Wait()
	close(results)
	successes := 0
	for err := range results {
		if err == nil {
			successes++
		} else {
			require.ErrorIs(t, err, ErrAlreadyResponded)
		}
	}
	require.Equal(t, 1, successes)
	require.Len(t, s.InteractionCalls(), 1)
}

func TestDeferredResponseFailureKeepsState(t *testing.T) {
	it, s := responseFixture(discordgo.InteractionApplicationCommand)
	require.NoError(t, it.Defer())
	s.SetResponseError(errors.New("transport"))
	require.Error(t, it.EditResponse("failed"))
	require.Equal(t, ResponseDeferredMessage, it.ResponseState())
	s.SetResponseError(nil)
	require.NoError(t, it.Followup("complete"))
	require.Equal(t, ResponseMessage, it.ResponseState())
}
func TestResponsePayloadShortcuts(t *testing.T) {
	it, s := responseFixture(discordgo.InteractionApplicationCommand)
	embed := &discordgo.MessageEmbed{Title: "result"}
	require.NoError(t, it.RespondEmbed(embed))
	require.Same(t, embed, s.InteractionCalls()[0].Response.Data.Embeds[0])
	file, fs := responseFixture(discordgo.InteractionApplicationCommand)
	require.NoError(t, file.RespondFile("report", "report.txt", strings.NewReader("data")))
	data := fs.InteractionCalls()[0].Response.Data
	require.Equal(t, "report", data.Content)
	require.Equal(t, "report.txt", data.Files[0].Name)
	content, err := io.ReadAll(data.Files[0].Reader)
	require.NoError(t, err)
	require.Equal(t, "data", string(content))
}
