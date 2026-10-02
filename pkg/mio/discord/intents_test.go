package discord

import (
	"testing"

	"github.com/bwmarrin/discordgo"
	"github.com/intrntsrfr/meido/pkg/mio"
)

func TestNewDiscordIntents(t *testing.T) {
	for _, tc := range []struct {
		name    string
		options []Option
		want    discordgo.Intent
	}{
		{"default", nil, discordgo.IntentsAllWithoutPrivileged},
		{"zero", []Option{WithIntents(0)}, 0},
		{"minimal", []Option{WithIntents(discordgo.IntentsGuilds)}, discordgo.IntentsGuilds},
		{"privileged", []Option{WithIntents(discordgo.IntentsGuildMembers | discordgo.IntentMessageContent)}, discordgo.IntentsGuildMembers | discordgo.IntentMessageContent},
		{"last option wins", []Option{WithIntents(discordgo.IntentsAll), WithIntents(0)}, 0},
	} {
		t.Run(tc.name, func(t *testing.T) {
			d := NewDiscord("test", 3, mio.NewDiscardLogger(), tc.options...)
			for i, sess := range d.Sessions {
				if got := sess.Real().Identify.Intents; got != tc.want {
					t.Errorf("shard %d intents = %v, want %v", i, got, tc.want)
				}
			}
		})
	}
}
