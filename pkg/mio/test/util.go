package test

import "github.com/intrntsrfr/meido/pkg/mio"

func NewTestConfig() mio.BotConfig {
	return mio.BotConfig{
		Token:  "asdf",
		Shards: 1,
	}
}
