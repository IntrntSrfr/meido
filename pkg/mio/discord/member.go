package discord

import (
	"fmt"

	"github.com/bwmarrin/discordgo"
)

// CachedMember reads local state only. Entries can be stale without member updates.
func (d *Discord) CachedMember(guildID, userID string) (*discordgo.Member, error) {
	return d.cachedMember(guildID, userID, false)
}

func (d *Discord) cachedMember(guildID, userID string, requireUpdates bool) (*discordgo.Member, error) {
	if guildID == "" || userID == "" {
		return nil, ErrMissingArgs
	}

	for _, sess := range d.Sessions {
		if requireUpdates {
			s := sess.Real()
			if s == nil || !s.StateEnabled || !sess.State().TrackMembers || s.Identify.Intents&discordgo.IntentsGuildMembers == 0 {
				continue
			}
		}

		if m, err := sess.State().Member(guildID, userID); err == nil {
			return m, nil
		}
	}

	return nil, discordgo.ErrStateNotFound
}

// FetchMember always requests a single member from Discord.
func (d *Discord) FetchMember(guildID, userID string, options ...discordgo.RequestOption) (*discordgo.Member, error) {
	if guildID == "" || userID == "" {
		return nil, ErrMissingArgs
	}

	return d.Sess.GuildMember(guildID, userID, options...)
}

// Member uses cached data only on shards receiving and tracking member updates.
func (d *Discord) Member(guildID, userID string) (*discordgo.Member, error) {
	if member, err := d.cachedMember(guildID, userID, true); err == nil {
		return member, nil
	}

	return d.FetchMember(guildID, userID)
}

// memberRoles finds both the highest role and the highest colored role in
// one pass. Missing assignments must not silently lower a member's rank.
func (d *Discord) memberRoles(gid string, member *discordgo.Member) (*discordgo.Role, *discordgo.Role, error) {
	if gid == "" || member == nil || (member.GuildID != "" && member.GuildID != gid) {
		return nil, nil, ErrMissingArgs
	}

	for _, sess := range d.Sessions {
		state := sess.State()
		guild, err := state.Guild(gid)
		if err != nil {
			continue
		}

		state.RLock()
		defer state.RUnlock()
		if !state.TrackRoles {
			return nil, nil, fmt.Errorf("guild %s: role tracking disabled", gid)
		}

		pending := make(map[string]bool, len(member.Roles))
		for _, id := range member.Roles {
			pending[id] = true
		}

		var top, colored *discordgo.Role

		for _, role := range guild.Roles {
			// The implicit @everyone role has the guild's ID.
			if role == nil || (role.ID != gid && !pending[role.ID]) {
				continue
			}

			delete(pending, role.ID)
			if top == nil || role.Position > top.Position {
				top = role
			}

			if role.Color != 0 && (colored == nil || role.Position > colored.Position) {
				colored = role
			}
		}

		if top == nil || len(pending) != 0 {
			return nil, nil, fmt.Errorf("guild %s: incomplete role data: %w", gid, discordgo.ErrStateNotFound)
		}

		return top, colored, nil
	}

	return nil, nil, discordgo.ErrStateNotFound
}

// MemberHighestRole uses the supplied member and the guild role cache.
func (d *Discord) MemberHighestRole(gid string, member *discordgo.Member) (*discordgo.Role, error) {
	role, _, err := d.memberRoles(gid, member)
	return role, err
}

// MemberHighestRolePosition returns an error if the hierarchy cannot be resolved.
func (d *Discord) MemberHighestRolePosition(gid string, member *discordgo.Member) (int, error) {
	role, err := d.MemberHighestRole(gid, member)
	if err != nil {
		return -1, err
	}

	return role.Position, nil
}

// MemberHighestColor returns zero when the member has no colored role.
func (d *Discord) MemberHighestColor(gid string, member *discordgo.Member) (int, error) {
	_, colored, err := d.memberRoles(gid, member)
	if err != nil || colored == nil {
		return 0, err
	}

	return colored.Color, nil
}

// HighestRole returns nil if the member or roles cannot be resolved.
func (d *Discord) HighestRole(gid, uid string) *discordgo.Role {
	member, err := d.Member(gid, uid)
	if err != nil {
		return nil
	}

	role, _ := d.MemberHighestRole(gid, member)
	return role
}

// HighestRolePosition returns -1 on failure. Use MemberHighestRolePosition for authorization.
func (d *Discord) HighestRolePosition(gid, uid string) int {
	role := d.HighestRole(gid, uid)
	if role == nil {
		return -1
	}

	return role.Position
}

// HighestColor returns zero if no color can be resolved.
func (d *Discord) HighestColor(gid, uid string) int {
	member, err := d.Member(gid, uid)
	if err != nil {
		return 0
	}

	color, _ := d.MemberHighestColor(gid, member)
	return color
}

// TargetRoleIsLowest verifies that the target ranks below both the actor and the bot.
func (d *Discord) TargetRoleIsLowest(gid string, actor, targetMember *discordgo.Member) bool {
	if targetMember == nil || targetMember.User == nil || d.BotUser() == nil || actor == nil {
		return false
	}

	guild, err := d.Guild(gid)
	if err != nil || guild.OwnerID == targetMember.User.ID {
		return false
	}

	target, err := d.MemberHighestRolePosition(gid, targetMember)
	if err != nil {
		return false
	}

	author, err := d.MemberHighestRolePosition(gid, actor)
	if err != nil || author <= target {
		return false
	}

	bot, err := d.Member(gid, d.BotUser().ID)
	if err != nil {
		return false
	}

	position, err := d.MemberHighestRolePosition(gid, bot)
	return err == nil && position > target
}
