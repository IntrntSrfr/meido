package search

import (
	"context"
	"testing"
	"time"

	"github.com/bwmarrin/discordgo"
	"github.com/intrntsrfr/meido/internal/module/search/service"
	iutils "github.com/intrntsrfr/meido/internal/utils"
	"github.com/intrntsrfr/meido/pkg/mio"
	"github.com/intrntsrfr/meido/pkg/mio/bot"
	"github.com/intrntsrfr/meido/pkg/mio/discord"
	"github.com/intrntsrfr/meido/pkg/mio/discord/mocks"
	"github.com/stretchr/testify/require"
)

func imageFixture(t *testing.T) (*module, *service.ImageSearch, *mocks.DiscordSessionMock) {
	cfg := mio.BotConfig{Token: "test", Shards: 1}
	session := mocks.NewDiscordSession("", 1)
	b, err := bot.NewBotBuilder(cfg).
		WithLogger(mio.NewDiscardLogger()).
		WithDiscord(discord.NewTestDiscord(&cfg, session, mio.NewDiscardLogger())).
		Build()
	require.NoError(t, err)
	m := New(b, "", "", mio.NewDiscardLogger()).(*module)
	search := service.NewImageSearch("owner", "results", nil, []string{"one", "two"},
		"image_search:next:token", "image_search:prev:token", "image_search:stop:token")
	m.imageCache.Set(search)
	return m, search, session
}

func imageInteraction(session *mocks.DiscordSessionMock, user, id string) *discord.DiscordMessageComponent {
	data := discordgo.MessageComponentInteractionData{CustomID: id}
	return &discord.DiscordMessageComponent{
		DiscordInteraction: &discord.DiscordInteraction{
			Sess: session,
			Interaction: &discordgo.Interaction{
				Type:    discordgo.InteractionMessageComponent,
				User:    &discordgo.User{ID: user},
				Message: &discordgo.Message{ID: "results"},
				Data:    data,
			},
		},
		Data: data,
	}
}

func TestImageButtonsDeliverAndAcknowledge(t *testing.T) {
	for _, action := range []string{"next", "prev", "stop"} {
		t.Run(action, func(t *testing.T) {
			m, search, s := imageFixture(t)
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
	m, search, s := imageFixture(t)
	handler := newImageComponentHandler(m)
	require.ErrorContains(t, handler.Handle(imageInteraction(s, "other", search.NextID)), "another user")
	require.ErrorContains(t, handler.Handle(imageInteraction(s, "owner", "image_search:next:wrong")), "no longer available")
	m.imageCache.Delete("results")
	m.imageCache.Delete("results")
	require.ErrorContains(t, handler.Handle(imageInteraction(s, "owner", search.NextID)), "no longer available")
	require.Empty(t, s.InteractionCalls())
}

func TestImageExpiryReleasesPendingClick(t *testing.T) {
	m, search, s := imageFixture(t)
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
	m, search, s := imageFixture(t)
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

type stubSearch struct{ *service.Service }

func (stubSearch) SearchGoogleImages(query string) ([]string, error) {
	return []string{"one", "two"}, nil
}

func (stubSearch) SearchYoutube(query string) ([]string, error) { return []string{"video"}, nil }

func TestSearchSlash(t *testing.T) {
	for _, name := range []string{"youtube", "image"} {
		t.Run(name, func(t *testing.T) {
			m, _, s := imageFixture(t)
			m.search = stubSearch{}
			ctx, cancel := context.WithCancel(context.Background())
			defer cancel()
			it := &discord.DiscordApplicationCommand{
				DiscordInteraction: &discord.DiscordInteraction{
					Sess: s,
					Interaction: &discordgo.Interaction{
						Type: discordgo.InteractionApplicationCommand,
						User: &discordgo.User{ID: "owner"},
					},
				},
				Data: discordgo.ApplicationCommandInteractionData{
					Options: []*discordgo.ApplicationCommandInteractionDataOption{
						{
							Name:  "query",
							Type:  discordgo.ApplicationCommandOptionString,
							Value: "cats",
						},
					}},
			}
			it.WithContext(ctx)
			cmd := searchSlash(m, name)
			if name == "youtube" {
				require.NoError(t, cmd.Handle(it))
				require.Equal(t, "https://youtube.com/watch?v=video", *s.InteractionCalls()[1].Edit.Content)
				return
			}
			finished := make(chan error, 1)
			go func() { finished <- cmd.Handle(it) }()
			require.Eventually(t, func() bool { _, ok := m.imageCache.Get("response"); return ok }, time.Second, time.Millisecond)
			search, _ := m.imageCache.Get("response")
			require.Equal(t, "owner", search.AuthorID())
			require.Equal(t, "Image [ 1 / 2 ]", (*s.InteractionCalls()[1].Edit.Embeds)[0].Footer.Text)
			click := imageInteraction(s, "owner", search.NextID)
			click.Interaction.Message.ID = "response"
			require.NoError(t, newImageComponentHandler(m).Handle(click))
			require.Eventually(t, func() bool { return len(s.InteractionCalls()) == 4 }, time.Second, time.Millisecond)
			require.Equal(t, "two", (*s.InteractionCalls()[3].Edit.Embeds)[0].Image.URL)
			cancel()
			require.NoError(t, <-finished)
			_, ok := m.imageCache.Get("response")
			require.False(t, ok)
		})
	}
}

func TestPrefixNoticePersistsThroughPagination(t *testing.T) {
	embed := iutils.PrefixNotice(&discordgo.MessageEmbed{
		Footer: &discordgo.MessageEmbedFooter{Text: "Image [ 1 / 2 ]"},
		Image:  &discordgo.MessageEmbedImage{URL: "one"},
	}, "image")
	search := service.NewImageSearch("owner", "response", embed, []string{"one", "two"}, "next", "prev", "stop")
	page := search.UpdateEmbed(1)
	require.Contains(t, page.Footer.Text, "Image [ 2 / 2 ]\n")
	require.Contains(t, page.Footer.Text, "/image")
	require.Equal(t, "one", embed.Image.URL)
}

func (stubSearch) GetWeatherData(query string) (*service.WeatherResponse, error) {
	return &service.WeatherResponse{Name: query, ID: 123}, nil
}

func TestWeatherEmbed(t *testing.T) {
	m := &module{search: stubSearch{}}
	embed, err := m.weather("Oslo")
	require.NoError(t, err)
	require.Contains(t, embed.Description, "Oslo")
	require.Contains(t, embed.Footer.Text, "openweathermap.org")
}
