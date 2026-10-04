package search

import (
	"context"
	"testing"
	"time"

	"github.com/bwmarrin/discordgo"
	"github.com/intrntsrfr/meido/internal/module/search/service"
	"github.com/intrntsrfr/meido/pkg/mio"
	"github.com/intrntsrfr/meido/pkg/mio/bot"
	"github.com/intrntsrfr/meido/pkg/mio/discord"
	"github.com/intrntsrfr/meido/pkg/mio/discord/mocks"
	"github.com/intrntsrfr/meido/pkg/utils"
	"github.com/stretchr/testify/require"
)

func imageFixture() (*module, *service.ImageSearch, *mocks.DiscordSessionMock) {
	cfg := utils.NewConfig()
	cfg.Set("shards", 1)
	session := mocks.NewDiscordSession("", 1)
	b := bot.NewBotBuilder(cfg).WithLogger(mio.NewDiscardLogger()).WithDiscord(discord.NewTestDiscord(cfg, session, mio.NewDiscardLogger())).Build()
	m := New(b, mio.NewDiscardLogger()).(*module)
	search := service.NewImageSearch(&discordgo.Message{ID: "request", Author: &discordgo.User{ID: "owner"}}, &discordgo.Message{ID: "results"}, []string{"one", "two"}, "image_search:next:token", "image_search:prev:token", "image_search:stop:token")
	m.imageCache.Set(search)
	return m, search, session
}
func imageInteraction(session *mocks.DiscordSessionMock, user, id string) *discord.DiscordMessageComponent {
	data := discordgo.MessageComponentInteractionData{CustomID: id}
	return &discord.DiscordMessageComponent{DiscordInteraction: &discord.DiscordInteraction{Sess: session, Interaction: &discordgo.Interaction{Type: discordgo.InteractionMessageComponent, User: &discordgo.User{ID: user}, Message: &discordgo.Message{ID: "results"}, Data: data}}, Data: data}
}
func TestImageButtonsDeliverAndAcknowledge(t *testing.T) {
	for _, action := range []string{"next", "prev", "stop"} {
		t.Run(action, func(t *testing.T) {
			m, search, s := imageFixture()
			id := "image_search:" + action + ":token"
			received := make(chan string, 1)
			go func() {
				select {
				case id := <-search.UpdateCh:
					received <- id
				case <-search.Done():
				}
			}()
			t.Cleanup(func() { m.imageCache.Delete("results") })
			require.NoError(t, newImageComponentHandler(m).Handle(imageInteraction(s, "owner", id)))
			select {
			case got := <-received:
				require.Equal(t, id, got)
			case <-time.After(time.Second):
				t.Fatal("button not delivered")
			}
			require.Equal(t, discordgo.InteractionResponseDeferredMessageUpdate, s.InteractionCalls()[0].Response.Type)
		})
	}
}
func TestImageButtonsRejectOtherUsersAndExpiredSearches(t *testing.T) {
	m, search, s := imageFixture()
	handler := newImageComponentHandler(m)
	require.ErrorContains(t, handler.Handle(imageInteraction(s, "other", search.NextID)), "another user")
	require.ErrorContains(t, handler.Handle(imageInteraction(s, "owner", "image_search:next:wrong")), "no longer available")
	m.imageCache.Delete("results")
	m.imageCache.Delete("results")
	require.ErrorContains(t, handler.Handle(imageInteraction(s, "owner", search.NextID)), "no longer available")
	require.Empty(t, s.InteractionCalls())
}
func TestImageExpiryReleasesPendingClick(t *testing.T) {
	m, search, s := imageFixture()
	result := make(chan error, 1)
	go func() { result <- newImageComponentHandler(m).Handle(imageInteraction(s, "owner", search.NextID)) }()
	require.Eventually(t, func() bool { return len(s.InteractionCalls()) == 1 }, time.Second, time.Millisecond)
	m.imageCache.Delete("results")
	select {
	case err := <-result:
		require.NoError(t, err)
	case <-time.After(time.Second):
		t.Fatal("click blocked after search expired")
	}
	calls := s.InteractionCalls()
	require.Len(t, calls, 2)
	require.Equal(t, discordgo.MessageFlagsEphemeral, calls[1].Followup.Flags)
}
func TestImageClickCancellation(t *testing.T) {
	m, search, s := imageFixture()
	it := imageInteraction(s, "owner", search.NextID)
	ctx, cancel := context.WithCancel(context.Background())
	it.WithContext(ctx)
	result := make(chan error, 1)
	go func() { result <- newImageComponentHandler(m).Handle(it) }()
	require.Eventually(t, func() bool { return len(s.InteractionCalls()) == 1 }, time.Second, time.Millisecond)
	cancel()
	require.ErrorIs(t, <-result, context.Canceled)
	m.imageCache.Delete("results")
}
