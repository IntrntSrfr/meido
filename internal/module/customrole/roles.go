package customrole

import (
	"database/sql"
	"errors"
	"fmt"
	"strings"
	"text/tabwriter"

	"github.com/bwmarrin/discordgo"
	"github.com/g4s8/hexcolor"
	"github.com/intrntsrfr/meido/pkg/mio/bot"
	"github.com/intrntsrfr/meido/pkg/mio/discord"
	"github.com/intrntsrfr/meido/pkg/utils/builders"
)

func (m *module) bind(gid string, user *discordgo.User, role *discordgo.Role) error {
	if user.Bot {
		return bot.UserError("Bots can't have custom roles.")
	}

	if role.ID == gid || role.Managed {
		return bot.UserError("Choose an editable role.")
	}

	row, err := m.db.GetCustomRole(gid, user.ID)
	if errors.Is(err, sql.ErrNoRows) {
		return m.db.CreateCustomRole(gid, user.ID, role.ID)
	}

	if err != nil {
		return err
	}

	row.RoleID = role.ID
	return m.db.UpdateCustomRole(row)
}

func (m *module) unbind(gid, uid string) error {
	row, err := m.db.GetCustomRole(gid, uid)
	if errors.Is(err, sql.ErrNoRows) {
		return bot.UserError("No custom role set.")
	}

	if err != nil {
		return err
	}

	return m.db.DeleteCustomRole(row.UID)
}

// Edits are always scoped to the caller. Only view accepts a different user.
func (m *module) myRole(
	gid string,
	author *discordgo.User,
	target *discordgo.User,
	action, value string,
) (*discordgo.MessageEmbed, error) {
	if action != "view" || target == nil {
		target = author
	}

	row, err := m.db.GetCustomRole(gid, target.ID)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, bot.UserError("No custom role set.")
	}

	if err != nil {
		return nil, err
	}

	d := m.Bot.Discord
	role, err := d.Role(gid, row.RoleID)
	if err != nil {
		return nil, bot.UserError("Could not find the custom role.")
	}

	if action == "view" {
		return builders.NewEmbedBuilder().
			WithTitle(fmt.Sprintf("Custom role for %v", target)).
			WithColor(role.Color).
			AddField("Name", role.Name, true).
			AddField("Color", fmt.Sprintf("#%06X", role.Color), true).
			Build(), nil
	}

	member, err := d.Member(gid, d.BotUser().ID)
	if err != nil {
		return nil, err
	}

	pos, err := d.MemberHighestRolePosition(gid, member)
	if err != nil {
		return nil, err
	}

	if role.ID == gid || role.Managed || role.Position >= pos {
		return nil, bot.UserError("I can't edit that role. Check the role hierarchy.")
	}

	params := &discordgo.RoleParams{}
	embed := builders.NewEmbedBuilder()
	value = strings.TrimSpace(value)
	switch action {
	case "name":
		if value == "" {
			return nil, bot.UserError("Enter a role name.")
		}

		params.Name = value
		embed.WithColor(role.Color).
			WithDescription(fmt.Sprintf("Role name changed from %v to %v", role.Name, value))
	case "color":
		clr, err := hexcolor.Parse("#" + strings.TrimPrefix(value, "#"))
		if err != nil {
			return nil, bot.UserError("Invalid color code.")
		}

		color := int(clr.R)<<16 | int(clr.G)<<8 | int(clr.B)
		params.Color = &color
		embed.WithColor(color).
			WithDescription(fmt.Sprintf("Color changed from #%06X to #%06X", role.Color, color))
	default:
		return nil, bot.UserError("Unknown role action.")
	}

	if _, err = d.Sess.GuildRoleEdit(gid, role.ID, params); err != nil {
		return nil, err
	}

	return embed.Build(), nil
}

func (m *module) roleReport(gid string) (string, error) {
	roles, err := m.db.GetCustomRolesByGuild(gid)
	if err != nil {
		return "", err
	}

	d := m.Bot.Discord
	g, err := d.Guild(gid)
	if err != nil {
		return "", err
	}

	var out strings.Builder
	fmt.Fprintf(&out, "Custom roles in %v | Amount: %v\n\n", g.Name, len(roles))
	w := tabwriter.NewWriter(&out, 0, 0, 1, ' ', tabwriter.Debug)
	fmt.Fprintln(w, "Role Name\tRole ID\tUser\tUser ID\tStatus")
	orphan := map[string]bool{}
	for _, row := range roles {
		role, err := d.Role(gid, row.RoleID)
		if err != nil {
			continue
		}

		user, status := "N/A", "Unknown"
		member, err := d.Member(gid, row.UserID)
		var rest *discordgo.RESTError
		missing := errors.As(err, &rest) && rest.Message != nil && rest.Message.Code == discordgo.ErrCodeUnknownMember
		switch {
		case err == nil:
			user, status = member.User.String(), "In guild"
		case missing:
			status = "User no longer in guild"
		}

		if _, seen := orphan[role.ID]; !seen {
			orphan[role.ID] = true
		}

		if !missing {
			orphan[role.ID] = false
		}

		fmt.Fprintf(w, "%v\t%v\t%v\t%v\t%v\n", role.Name, role.ID, user, row.UserID, status)
	}

	w.Flush()
	out.WriteString("\nRoles without users:\n")
	for _, role := range g.Roles {
		if orphan[role.ID] {
			fmt.Fprintf(&out, "%v (%v)\n", role.Name, role.ID)
		}
	}

	return out.String(), nil
}

func (m *module) roleError(msg *discord.DiscordMessage, err error) {
	var userErr bot.UserError

	if errors.As(err, &userErr) {
		_, _ = msg.Reply(userErr.Error())
		return
	}

	m.Logger.Error("Custom role operation failed", "error", err)
	_, _ = msg.Reply("There was an issue, please try again!")
}
