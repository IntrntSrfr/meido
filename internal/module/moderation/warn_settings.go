package moderation

import (
	"fmt"
	"strconv"
	"time"

	"github.com/bwmarrin/discordgo"
	"github.com/intrntsrfr/meido/pkg/mio/bot"
	"github.com/intrntsrfr/meido/pkg/mio/discord"
	"github.com/intrntsrfr/meido/pkg/utils"
	"github.com/intrntsrfr/meido/pkg/utils/builders"
)

func newModerationSettingsCommand(m *module) *bot.ModuleCommand {
	return &bot.ModuleCommand{
		Mod:              m,
		Name:             "moderationsettings",
		Description:      "Moderation settings:\n- Toggle warn system [enable / disable]\n- Set max warns [0 - 10]\n- Set warn duration [0 (forever) - 365]",
		Triggers:         []string{"m?settings moderation"},
		Usage:            "m?settings moderation warns [enable / disable]\nm?settings moderation maxwarns [0 - 10]\nm?settings moderation warnduration [0 - 365]",
		Cooldown:         time.Second * 2,
		CooldownScope:    bot.CooldownScopeChannel,
		RequiredPerms:    discordgo.PermissionAdministrator,
		CheckBotPerms:    false,
		RequiresUserType: bot.UserTypeAny,
		AllowedTypes:     discord.MessageTypeCreate,
		AllowDMs:         false,
		Enabled:          true,
		Execute:          m.moderationsettingsCommand,
	}
}

var (
	warnsEnabledText     = map[bool]string{true: "Enabled", false: "Disabled"}
	warnsEnabledSettings = map[string]bool{"enable": true, "disable": false}
)

func (m *module) moderationsettingsCommand(msg *discord.DiscordMessage) {
	if len(msg.Args()) < 2 {
		return
	}
	gc, err := m.db.GetGuild(msg.GuildID())
	if err != nil {
		_, _ = msg.Reply("There was an issue, please try again!")
		return
	}

	switch len(msg.Args()) {
	case 2:
		embed := builders.NewEmbedBuilder().
			WithTitle("Moderation settings").
			WithOkColor().
			AddField("Warnings", warnsEnabledText[gc.UseWarns], true).
			AddField("Max warnings", fmt.Sprint(gc.MaxWarns), true).
			AddField("Warning duration", fmt.Sprintf("%v days", gc.WarnDuration), true)
		_, _ = msg.ReplyEmbed(embed.Build())
	case 4:
		switch msg.Args()[2] {
		case "warns":
			if v, ok := warnsEnabledSettings[msg.Args()[3]]; ok && gc.UseWarns != v {
				gc.UseWarns = v
				if err := m.db.UpdateGuild(gc); err != nil {
					_, _ = msg.Reply("There was an issue, please try again!")
					return
				}
				_, _ = msg.Reply(fmt.Sprintf("Warnings: %v -> %v", !gc.UseWarns, gc.UseWarns))
			}
		case "maxwarns":
			n, err := strconv.Atoi(msg.Args()[3])
			if err != nil {
				_, _ = msg.Reply("Please provide a number between 0 and 10")
				return
			}

			before := gc.MaxWarns
			n = utils.Clamp(0, 10, n)
			gc.MaxWarns = n
			if err := m.db.UpdateGuild(gc); err != nil {
				_, _ = msg.Reply("There was an issue, please try again!")
				return
			}
			_, _ = msg.Reply(fmt.Sprintf("Max warnings: %v -> %v", before, n))
		case "warnduration":
			n, err := strconv.Atoi(msg.Args()[3])
			if err != nil {
				_, _ = msg.Reply("Please provide a number between 0 and 365")
				return
			}

			before := gc.WarnDuration
			n = utils.Clamp(0, 365, n)
			gc.WarnDuration = n
			if err := m.db.UpdateGuild(gc); err != nil {
				_, _ = msg.Reply("There was an issue, please try again!")
				return
			}
			_, _ = msg.Reply(fmt.Sprintf("Warn duration: %v days -> %v days", before, n))
		}
	}
}
