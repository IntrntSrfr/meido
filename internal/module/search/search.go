package search

import (
	"fmt"
	"strings"
	"time"

	"github.com/bwmarrin/discordgo"
	"github.com/google/uuid"
	"github.com/intrntsrfr/meido/internal/module/search/service"
	iutils "github.com/intrntsrfr/meido/internal/utils"
	"github.com/intrntsrfr/meido/pkg/mio"
	"github.com/intrntsrfr/meido/pkg/mio/bot"
	"github.com/intrntsrfr/meido/pkg/mio/discord"
	"github.com/intrntsrfr/meido/pkg/utils/builders"
)

type module struct {
	*bot.ModuleBase
	search interface {
		GetWeatherData(string) (*service.WeatherResponse, error)
		SearchGoogleImages(string) ([]string, error)
		SearchYoutube(string) ([]string, error)
	}

	imageCache *service.ImageSearchCache
}

const (
	imageSearchHandler string = "image_search"
)

func New(b *bot.Bot, logger mio.Logger) bot.Module {
	logger = logger.Named("Search")
	return &module{
		ModuleBase: bot.NewModule(b, "Search", logger),
		search:     service.NewService(b.Config.GetString("youtube_token"), b.Config.GetString("open_weather_key")),
		imageCache: service.NewImageSearchCache(),
	}
}

func (m *module) Hook() error {
	if err := m.RegisterApplicationCommands(
		newWeatherSlash(m),
		searchSlash(m, "youtube"),
		searchSlash(m, "image"),
	); err != nil {
		return err
	}

	if err := m.RegisterMessageComponents(newImageComponentHandler(m)); err != nil {
		return err
	}

	if err := m.RegisterCommands(
		newWeatherCommand(m),
		newYouTubeCommand(m),
		newImageCommand(m),
	); err != nil {
		return err
	}

	return nil
}

func newWeatherCommand(m *module) *bot.ModuleCommand {
	return &bot.ModuleCommand{
		Mod:              m,
		Name:             "weather",
		Description:      "Finds the weather at a provided location",
		Triggers:         []string{"m?weather"},
		Usage:            "m?weather [city]",
		Cooldown:         0,
		CooldownScope:    bot.CooldownScopeChannel,
		RequiredPerms:    0,
		CheckBotPerms:    false,
		RequiresUserType: bot.UserTypeAny,
		AllowedTypes:     discord.MessageTypeCreate,
		AllowDMs:         true,
		Enabled:          true,
		Execute: func(msg *discord.DiscordMessage) {
			if len(msg.Args()) < 2 {
				return
			}

			query := strings.TrimSpace(strings.Join(msg.RawArgs()[1:], " "))
			if query == "" {
				return
			}

			embed, err := m.weather(query)
			if err != nil {
				_, _ = msg.Reply(err.Error())
				return
			}

			_, _ = msg.ReplyEmbed(embed)
		},
	}
}

func newWeatherSlash(m *module) *bot.ModuleApplicationCommand {
	cmd := bot.NewSlashCommand(m, "weather").
		Description("Look up the weather in a city").
		AddOption(&discordgo.ApplicationCommandOption{
			Name:        "city",
			Description: "City name and optional country code",
			Type:        discordgo.ApplicationCommandOptionString,
			Required:    true,
		})

	run := func(it *discord.DiscordApplicationCommand) error {
		city, err := it.OptionString("city")
		if err != nil || strings.TrimSpace(city) == "" {
			return bot.UserError("Enter a city.")
		}

		if err := it.Defer(); err != nil {
			return err
		}

		embed, err := m.weather(strings.TrimSpace(city))
		if err != nil {
			return err
		}

		return iutils.EditEmbed(it, embed)
	}

	return cmd.Handle(run).Build()
}

func (m *module) weather(query string) (*discordgo.MessageEmbed, error) {
	d, err := m.search.GetWeatherData(query)
	if err != nil {
		return nil, bot.UserError("I could not find that city :(")
	}

	f := iutils.CelsiusToFahrenheit
	link := fmt.Sprintf("https://openweathermap.org/city/%d", d.ID)

	embed := builders.NewEmbedBuilder().
		WithDescription(fmt.Sprintf("Weather in [%s, %s](%s)", d.Name, d.Sys.Country, link)).
		WithOkColor()

	if len(d.Weather) > 0 {
		embed.AddField("⛅ Weather", d.Weather[0].Main, true)
	}

	embed.AddField("🌡️ Temperature", fmt.Sprintf("%.1f°C / %.1f°F", d.Main.Temp, f(d.Main.Temp)), true).
		AddField("Min | Max", fmt.Sprintf("%.1f°C | %.1f°C\n%.1f°F | %.1f°F",
			d.Main.TempMin, d.Main.TempMax, f(d.Main.TempMin), f(d.Main.TempMax)), true).
		AddField("💨 Wind", fmt.Sprintf("%.1f m/s", d.Wind.Speed), true).
		AddField("🌅 Sunrise", fmt.Sprintf("<t:%v:R>", d.Sys.Sunrise), true).
		AddField("🌇 Sunset", fmt.Sprintf("<t:%v:R>", d.Sys.Sunset), true).
		WithFooter("Powered by openweathermap.org", "")

	return embed.Build(), nil
}

func newYouTubeCommand(m *module) *bot.ModuleCommand {
	return &bot.ModuleCommand{
		Mod:              m,
		Name:             "youtube",
		Description:      "Search for a YouTube video",
		Triggers:         []string{"m?youtube", "m?yt"},
		Usage:            "m?yt [query]",
		Cooldown:         time.Second * 2,
		CooldownScope:    bot.CooldownScopeChannel,
		RequiredPerms:    0,
		CheckBotPerms:    false,
		RequiresUserType: bot.UserTypeAny,
		AllowedTypes:     discord.MessageTypeCreate,
		AllowDMs:         true,
		Enabled:          true,
		Execute: func(msg *discord.DiscordMessage) {
			if len(msg.Args()) < 2 {
				return
			}

			query := strings.TrimSpace(strings.Join(msg.RawArgs()[1:], " "))
			if query == "" {
				return
			}

			url, err := m.youtube(query)
			if err != nil {
				_, _ = msg.Reply(err.Error())
				return
			}

			_, _ = msg.Reply(url)
		},
	}
}

func newImageCommand(m *module) *bot.ModuleCommand {
	return &bot.ModuleCommand{
		Mod:              m,
		Name:             "image",
		Description:      "Search for an image",
		Triggers:         []string{"m?image", "m?img", "m?im"},
		Usage:            "m?img [query]",
		Cooldown:         time.Second * 2,
		CooldownScope:    bot.CooldownScopeChannel,
		RequiredPerms:    0,
		CheckBotPerms:    false,
		RequiresUserType: bot.UserTypeAny,
		AllowedTypes:     discord.MessageTypeCreate,
		AllowDMs:         true,
		Enabled:          true,
		Execute: func(msg *discord.DiscordMessage) {
			if len(msg.Args()) < 2 {
				return
			}

			query := strings.Join(msg.Args()[1:], " ")
			_ = m.imageResults(query, msg, nil)
		},
	}
}

func newImageComponentHandler(m *module) *bot.ModuleMessageComponent {
	return &bot.ModuleMessageComponent{
		Mod:               m,
		Name:              imageSearchHandler + ":{action}:{session}",
		InteractionPolicy: bot.InteractionPolicy{Enabled: true},
		Handle: func(it *discord.DiscordMessageComponent) error {
			if it.Interaction.Message == nil {
				return bot.UserError("This search is no longer available.")
			}

			search, ok := m.imageCache.Get(it.Interaction.Message.ID)
			if !ok {
				return bot.UserError("This search is no longer available.")
			}

			if it.AuthorID() != search.AuthorID() {
				return bot.UserError("This search belongs to another user.")
			}

			id := it.Data.CustomID
			if id != search.NextID && id != search.PrevID && id != search.StopID {
				return bot.UserError("This search is no longer available.")
			}

			select {
			case <-search.Done():
				return bot.UserError("This search is no longer available.")
			default:
			}

			if err := it.DeferUpdate(); err != nil {
				return err
			}

			select {
			case search.UpdateCh <- id:
				return nil
			case <-search.Done():
				_, err := it.FollowupComplex(&discordgo.WebhookParams{
					Content: "This search is no longer available.",
					Flags:   discordgo.MessageFlagsEphemeral,
				})
				return err
			case <-it.Context().Done():
				return it.Context().Err()
			}
		},
	}
}

func (m *module) youtube(query string) (string, error) {
	ids, err := m.search.SearchYoutube(query)
	if err != nil {
		return "", bot.UserError("There was an issue, please try again!")
	}

	if len(ids) == 0 {
		return "", bot.UserError("I got no results for that :(")
	}

	return "https://youtube.com/watch?v=" + ids[0], nil
}

func searchSlash(m *module, name string) *bot.ModuleApplicationCommand {
	description := "Search for images"
	if name == "youtube" {
		description = "Search for a YouTube video"
	}

	cmd := bot.NewSlashCommand(m, name).
		Description(description).
		Cooldown(2*time.Second, bot.CooldownScopeChannel).
		AddOption(&discordgo.ApplicationCommandOption{
			Name:        "query",
			Description: "What to search for",
			Type:        discordgo.ApplicationCommandOptionString,
			Required:    true,
		})

	run := func(it *discord.DiscordApplicationCommand) error {
		query, err := it.OptionString("query")
		query = strings.TrimSpace(query)
		if err != nil || query == "" {
			return bot.UserError("Enter a search query.")
		}

		if err := it.Defer(); err != nil {
			return err
		}

		if name == "image" {
			return m.imageResults(query, nil, it)
		}

		url, err := m.youtube(query)
		if err != nil {
			return err
		}

		return it.EditResponse(url)
	}

	return cmd.Handle(run).Build()
}

// Both command forms share one owner-checked button session and inactivity timeout.
func (m *module) imageResults(
	query string,
	msg *discord.DiscordMessage,
	it *discord.DiscordApplicationCommand,
) error {
	links, err := m.search.SearchGoogleImages(query)
	if err != nil || len(links) == 0 {
		text := "I found 0 results for that :("
		if err != nil {
			text = "There was an issue, please try again!"
		}

		if msg != nil {
			_, err = msg.Reply(text)
			return err
		}

		return bot.UserError(text)
	}

	token := uuid.New().String()
	next := imageSearchHandler + ":next:" + token
	prev := imageSearchHandler + ":prev:" + token
	stop := imageSearchHandler + ":stop:" + token

	embed := builders.NewEmbedBuilder().
		WithTitle("Image search results").
		WithOkColor().
		WithImageUrl(links[0]).
		WithFooter(fmt.Sprintf("Image [ 1 / %d ]", len(links)), "").
		Build()

	buttons := builders.NewActionRowBuilder().
		AddButton("⬅️", discordgo.PrimaryButton, prev).
		AddButton("➡️", discordgo.PrimaryButton, next).
		AddButton("⏹️", discordgo.PrimaryButton, stop).
		Build()

	components := []discordgo.MessageComponent{buttons}
	var reply *discordgo.Message
	var ownerID string
	var sess discord.DiscordSession
	var done <-chan struct{}

	if msg != nil {
		ownerID, sess = msg.AuthorID(), msg.Sess
		reply, err = msg.ReplyComplex(&discordgo.MessageSend{
			Embeds:     []*discordgo.MessageEmbed{iutils.PrefixNotice(embed, "image")},
			Components: components,
		})
	} else {
		ownerID = it.AuthorID()
		sess = it.Sess
		done = it.Context().Done()
		reply, err = it.EditResponseComplex(&discordgo.WebhookEdit{
			Embeds:     &[]*discordgo.MessageEmbed{embed},
			Components: &components,
		})
	}

	if err != nil {
		return err
	}

	search := service.NewImageSearch(ownerID, reply.ID, embed, links, next, prev, stop)
	m.imageCache.Set(search)
	defer m.imageCache.Delete(reply.ID)

	for {
		var edit discordgo.WebhookEdit
		select {
		case <-done:
			return nil
		case action := <-search.UpdateCh:
			if action == stop {
				err := sess.ChannelMessageDelete(reply.ChannelID, reply.ID)
				if msg != nil {
					_ = msg.Sess.ChannelMessageDelete(msg.ChannelID(), msg.ID())
				}

				return err
			}

			delta := 1
			if action == prev {
				delta = -1
			}

			edit.Embeds = &[]*discordgo.MessageEmbed{search.UpdateEmbed(delta)}
		case <-time.After(15 * time.Second):
			edit.Components = &[]discordgo.MessageComponent{}
		}

		if it != nil {
			_, err = it.EditResponseComplex(&edit)
		} else {
			_, err = sess.ChannelMessageEditComplex(&discordgo.MessageEdit{
				ID:         reply.ID,
				Channel:    reply.ChannelID,
				Embeds:     edit.Embeds,
				Components: edit.Components,
			})
		}

		if err != nil || edit.Components != nil {
			return err
		}
	}
}
