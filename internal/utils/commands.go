package utils

import (
	"strconv"

	"github.com/bwmarrin/discordgo"
	"github.com/intrntsrfr/meido/pkg/mio/discord"
)

// PrefixNotice is only for embeds produced by legacy commands.
func PrefixNotice(embed *discordgo.MessageEmbed, replacement string) *discordgo.MessageEmbed {
	if embed.Footer == nil {
		embed.Footer = &discordgo.MessageEmbedFooter{}
	}
	if embed.Footer.Text != "" {
		embed.Footer.Text += "\n"
	}
	embed.Footer.Text += "Prefix commands are being phased out. Use /" + replacement + " instead."
	return embed
}

func EditEmbed(it *discord.DiscordApplicationCommand, embed *discordgo.MessageEmbed) error {
	_, err := it.EditResponseComplex(&discordgo.WebhookEdit{Embeds: &[]*discordgo.MessageEmbed{embed}})
	return err
}

func ValidID(id string) bool {
	n, err := strconv.ParseUint(id, 10, 64)
	return err == nil && n != 0 && strconv.FormatUint(n, 10) == id
}
