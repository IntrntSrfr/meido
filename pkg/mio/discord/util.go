package discord

import (
	"io"

	"github.com/intrntsrfr/meido/pkg/mio"
	"github.com/intrntsrfr/meido/pkg/mio/discord/mocks"
	"github.com/intrntsrfr/meido/pkg/mio/test"
)

func NewTestDiscord(conf *mio.BotConfig, sess DiscordSession, logger mio.Logger) *Discord {
	if conf == nil {
		cfg := test.NewTestConfig()
		conf = &cfg
	}
	if sess == nil {
		sess = mocks.NewDiscordSession(conf.Token, conf.Shards)
	}
	if logger == nil {
		logger = mio.NewLogger(io.Discard)
	}
	d := NewDiscord(conf.Token, conf.Shards, logger)
	d.Sess = sess
	d.Sessions = []DiscordSession{d.Sess}
	return d
}
