package mio

import (
	"errors"
	"strings"
)

type BotConfig struct {
	Token    string   `json:"token"`
	Shards   int      `json:"shards"`
	OwnerIDs []string `json:"owner_ids"`
}

func (c BotConfig) Validate() error {
	if strings.TrimSpace(c.Token) == "" {
		return errors.New("discord token is required")
	}
	if c.Shards < 1 {
		return errors.New("shards must be greater than zero")
	}
	return nil
}
