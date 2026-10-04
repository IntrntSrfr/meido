package bot

import (
	"context"
	"errors"
	"fmt"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/bwmarrin/discordgo"
	"github.com/intrntsrfr/meido/pkg/mio"
	"github.com/intrntsrfr/meido/pkg/mio/discord"
	"github.com/intrntsrfr/meido/pkg/mio/discord/mocks"
	"github.com/stretchr/testify/require"
)

func interactionFixture() (*Bot, *testModule, *mocks.DiscordSessionMock) {
	b := NewTestBot()
	m := NewTestModule(b, "testing", mio.NewDiscardLogger())
	b.RegisterModule(m)
	return b, m, b.Discord.Sess.(*mocks.DiscordSessionMock)
}
func commandInteraction(b *Bot, c *ModuleApplicationCommand) *discord.DiscordApplicationCommand {
	it := NewTestApplicationCommandInteraction(b, "guild")
	it.Interaction.Member.User.ID = "user"
	data := discordgo.ApplicationCommandInteractionData{Name: c.Name, CommandType: c.Type}
	it.Interaction.Data = data
	return &discord.DiscordApplicationCommand{DiscordInteraction: it, Data: data}
}
func TestInteractionAccessAndCooldown(t *testing.T) {
	permissions := int64(discordgo.PermissionManageMessages | discordgo.PermissionManageChannels)
	for _, tc := range []struct {
		name                string
		user, bot           int64
		dm, owner, disabled bool
		allowed             bool
	}{
		{name: "allowed", user: permissions, bot: permissions, allowed: true},
		{name: "missing one user bit", user: discordgo.PermissionManageMessages, bot: permissions},
		{name: "missing bot bit", user: permissions, bot: discordgo.PermissionManageChannels},
		{name: "administrator", user: discordgo.PermissionAdministrator, bot: discordgo.PermissionAdministrator, allowed: true},
		{name: "DM", user: permissions, bot: permissions, dm: true},
		{name: "owner restriction", user: permissions, bot: permissions, owner: true},
		{name: "disabled", user: permissions, bot: permissions, disabled: true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			b, m, s := interactionFixture()
			called := 0
			builder := NewSlashCommand(m, "test").RequireUserPermissions(permissions).RequireBotPermissions(permissions).Cooldown(time.Minute, CooldownScopeUser).Enabled(!tc.disabled).Handle(func(*discord.DiscordApplicationCommand) error { called++; return nil })
			if tc.owner {
				builder.RequireBotOwner()
			}
			cmd := builder.Build()
			it := commandInteraction(b, cmd)
			it.Interaction.Member.Permissions = tc.user
			it.Interaction.AppPermissions = tc.bot
			if tc.dm {
				it.Interaction.GuildID = ""
			}
			m.runApplicationCommand(cmd, it)
			if tc.allowed {
				require.Equal(t, 1, called)
				m.runApplicationCommand(cmd, commandInteractionWithPermissions(b, cmd, permissions))
				require.Equal(t, 1, called)
			} else {
				require.Zero(t, called)
				require.Len(t, s.InteractionCalls(), 1)
				require.Equal(t, discordgo.MessageFlagsEphemeral, s.InteractionCalls()[0].Response.Data.Flags)
				// A denied attempt must not reserve the cooldown.
				cmd.Enabled = true
				cmd.BotOwnerOnly = false
				m.runApplicationCommand(cmd, commandInteractionWithPermissions(b, cmd, permissions))
				require.Equal(t, 1, called)
			}
		})
	}
}
func commandInteractionWithPermissions(b *Bot, c *ModuleApplicationCommand, mask int64) *discord.DiscordApplicationCommand {
	it := commandInteraction(b, c)
	it.Interaction.Member.Permissions = mask
	it.Interaction.AppPermissions = mask
	return it
}
func TestInteractionConcurrentCooldownAndFailure(t *testing.T) {
	b, m, _ := interactionFixture()
	var called atomic.Int32
	cmd := NewSlashCommand(m, "test").Cooldown(time.Minute, CooldownScopeUser).Handle(func(*discord.DiscordApplicationCommand) error { called.Add(1); return errors.New("store unavailable") }).Build()
	var wg sync.WaitGroup
	for i := 0; i < 16; i++ {
		wg.Add(1)
		go func() { defer wg.Done(); m.runApplicationCommand(cmd, commandInteraction(b, cmd)) }()
	}
	wg.Wait()
	require.Equal(t, int32(1), called.Load())
	// Names shared by context menu and slash commands have separate cooldowns.
	other := NewModuleApplicationCommandBuilder(m, "test").Type(discordgo.UserApplicationCommand).Cooldown(time.Minute, CooldownScopeUser).Handle(func(*discord.DiscordApplicationCommand) error { called.Add(1); return nil }).Build()
	m.runApplicationCommand(other, commandInteraction(b, other))
	require.Equal(t, int32(2), called.Load())
}
func TestInteractionErrorResponses(t *testing.T) {
	for _, tc := range []struct {
		name    string
		before  func(*discord.DiscordInteraction) error
		err     error
		calls   int
		content string
	}{
		{name: "user error", err: fmt.Errorf("wrapped: %w", UserError("Try another value.")), calls: 1, content: "Try another value."},
		{name: "internal error", err: errors.New("secret database password"), calls: 1, content: "Something went wrong. Please try again."},
		{name: "deferred", before: func(it *discord.DiscordInteraction) error { return it.Defer() }, err: UserError("Try again."), calls: 2, content: "Try again."},
		{name: "already responded", before: func(it *discord.DiscordInteraction) error { return it.Respond("success") }, err: errors.New("later failure"), calls: 1},
	} {
		t.Run(tc.name, func(t *testing.T) {
			b, m, s := interactionFixture()
			cmd := NewSlashCommand(m, "test").Handle(func(it *discord.DiscordApplicationCommand) error {
				if tc.before != nil {
					if err := tc.before(it.DiscordInteraction); err != nil {
						return err
					}
				}
				return tc.err
			}).Build()
			m.runApplicationCommand(cmd, commandInteraction(b, cmd))
			calls := s.InteractionCalls()
			require.Len(t, calls, tc.calls)
			if tc.content != "" {
				last := calls[len(calls)-1]
				if last.Edit != nil {
					require.Equal(t, tc.content, *last.Edit.Content)
				} else {
					require.Equal(t, tc.content, last.Response.Data.Content)
				}
			}
		})
	}
	t.Run("deferred update is not overwritten", func(t *testing.T) {
		b, m, s := interactionFixture()
		it := NewTestMessageComponentInteraction(b, "guild", "next")
		cmd := &ModuleMessageComponent{Name: "next", InteractionPolicy: InteractionPolicy{Enabled: true}, Handle: func(it *discord.DiscordMessageComponent) error {
			if err := it.DeferUpdate(); err != nil {
				return err
			}
			return errors.New("failed")
		}}
		m.runMessageComponent(cmd, &discord.DiscordMessageComponent{DiscordInteraction: it})
		require.Len(t, s.InteractionCalls(), 1)
	})
	t.Run("panic gets a safe response", func(t *testing.T) {
		b, m, s := interactionFixture()
		cmd := NewSlashCommand(m, "test").Handle(func(*discord.DiscordApplicationCommand) error { panic("secret") }).Build()
		m.runApplicationCommand(cmd, commandInteraction(b, cmd))
		require.Len(t, s.InteractionCalls(), 1)
		require.NotContains(t, s.InteractionCalls()[0].Response.Data.Content, "secret")
	})
}
func TestSubcommandDispatchAndAutocomplete(t *testing.T) {
	b, m, s := interactionFixture()
	done := make(chan string, 1)
	cmd := NewSlashCommand(m, "tags").Group("saved", "Saved tags",
		Subcommand("show", "Show a tag").AddOption(&discordgo.ApplicationCommandOption{Name: "name", Type: discordgo.ApplicationCommandOptionString}).
			Autocomplete("name", func(it *discord.DiscordAutocomplete) error { return it.SuggestStrings(it.FocusedValue() + "llo") }).
			Handle(func(it *discord.DiscordApplicationCommand) error {
				name, err := it.OptionString("name")
				if err == nil {
					done <- name
				}
				return err
			}),
	).Cooldown(time.Minute, CooldownScopeUser).Build()
	require.NoError(t, m.RegisterApplicationCommands(cmd))
	require.NoError(t, b.ValidateInteractions())
	data := discordgo.ApplicationCommandInteractionData{Name: "tags", CommandType: discordgo.ChatApplicationCommand, Options: []*discordgo.ApplicationCommandInteractionDataOption{{Name: "saved", Type: discordgo.ApplicationCommandOptionSubCommandGroup, Options: []*discordgo.ApplicationCommandInteractionDataOption{{Name: "show", Type: discordgo.ApplicationCommandOptionSubCommand, Options: []*discordgo.ApplicationCommandInteractionDataOption{{Name: "name", Type: discordgo.ApplicationCommandOptionString, Value: "he", Focused: true}}}}}}}
	it := commandInteraction(b, cmd)
	it.Data = data
	it.Interaction.Data = data
	it.Interaction.Type = discordgo.InteractionApplicationCommandAutocomplete
	m.runApplicationCommand(cmd, it)
	require.Equal(t, "hello", s.InteractionCalls()[0].Response.Data.Choices[0].Value)
	// Autocomplete did not consume the execution cooldown.
	next := commandInteraction(b, cmd)
	next.Interaction.Data = data
	require.True(t, m.HandleInteraction(next.DiscordInteraction))
	select {
	case name := <-done:
		require.Equal(t, "he", name)
	case <-time.After(time.Second):
		t.Fatal("subcommand not called")
	}
	require.True(t, cmd.Options[0].Options[0].Options[0].Autocomplete)
}
func TestInvalidCommandTrees(t *testing.T) {
	handler := func(*discord.DiscordApplicationCommand) error { return nil }
	for _, build := range []func(){
		func() { NewSlashCommand(nil, "x").Build() },
		func() {
			NewSlashCommand(nil, "x").Handle(handler).AddSubcommand(Subcommand("a", "A").Handle(handler)).Build()
		},
		func() {
			NewSlashCommand(nil, "x").AddOption(&discordgo.ApplicationCommandOption{Name: "value", Type: discordgo.ApplicationCommandOptionString}).AddSubcommand(Subcommand("a", "A").Handle(handler)).Build()
		},
		func() {
			NewSlashCommand(nil, "x").AddSubcommand(Subcommand("a", "A").Handle(handler)).AddSubcommand(Subcommand("a", "A").Handle(handler)).Build()
		},
		func() { NewSlashCommand(nil, "x").Group("empty", "Empty").Build() },
		func() {
			NewSlashCommand(nil, "x").Handle(handler).Autocomplete("missing", func(*discord.DiscordAutocomplete) error { return nil }).Build()
		},
	} {
		require.Panics(t, build)
	}
}
func TestRouteParityAndOwnership(t *testing.T) {
	b, m, s := interactionFixture()
	done := make(chan string, 2)
	require.NoError(t, m.Component("help:{owner}:{page}").RequireAuthor("owner").Handle(func(it *discord.DiscordMessageComponent) error {
		page, err := it.ParamInt("page")
		if err == nil {
			done <- fmt.Sprint(page)
		}
		return err
	}))
	require.NoError(t, m.Modal("help:{owner}:{page}").RequireAuthor("owner").Handle(func(it *discord.DiscordModalSubmit) error { done <- it.Param("page"); return nil }))
	require.Error(t, m.Component("help:user:{number}").Handle(func(*discord.DiscordMessageComponent) error { return nil }))
	require.Error(t, m.Modal("bad:{id}").RequireAuthor("absent").Handle(func(*discord.DiscordModalSubmit) error { return nil }))
	require.NoError(t, b.ValidateInteractions())
	for _, it := range []*discord.DiscordInteraction{NewTestMessageComponentInteraction(b, "guild", "help:user:2"), NewTestModalSubmitInteraction(b, "guild", "help:user:2")} {
		it.Interaction.Member.User.ID = "user"
		require.True(t, m.HandleInteraction(it))
		select {
		case got := <-done:
			require.Equal(t, "2", got)
		case <-time.After(time.Second):
			t.Fatal("route not called")
		}
	}
	bad := NewTestMessageComponentInteraction(b, "guild", "help:other:2")
	bad.Interaction.Member.User.ID = "user"
	m.runMessageComponent(m.messageComponents["help:{owner}:{page}"], &discord.DiscordMessageComponent{DiscordInteraction: bad, RouteParams: discord.RouteParams{"owner": "other", "page": "2"}})
	require.Len(t, s.InteractionCalls(), 1)
	require.Contains(t, s.InteractionCalls()[0].Response.Data.Content, "another user")
	unknown := NewTestMessageComponentInteraction(b, "guild", "gone")
	b.EventHandler.HandleInteraction(unknown)
	require.Contains(t, s.InteractionCalls()[1].Response.Data.Content, "no longer available")
}
func TestGlobalRegistrationAndContextMenus(t *testing.T) {
	b, m, _ := interactionFixture()
	other := NewTestModule(b, "other", mio.NewDiscardLogger())
	b.RegisterModule(other)
	handler := func(*discord.DiscordMessageComponent) error { return nil }
	require.NoError(t, m.Component("help:{page}").Handle(handler))
	require.NoError(t, other.Component("help:1").Handle(handler))
	require.Error(t, b.ValidateInteractions())
	// Invalid configuration is rejected before any session is opened.
	require.Error(t, b.Run(context.Background()))
	require.False(t, b.Discord.Sess.(*mocks.DiscordSessionMock).IsOpen)
	delete(other.messageComponents, "help:1")
	calls := make(chan string, 2)
	slash := NewSlashCommand(m, "inspect").Handle(func(*discord.DiscordApplicationCommand) error { calls <- "slash"; return nil }).Build()
	menu := NewModuleApplicationCommandBuilder(m, "inspect").Type(discordgo.UserApplicationCommand).Handle(func(*discord.DiscordApplicationCommand) error { calls <- "menu"; return nil }).Build()
	require.NoError(t, m.RegisterApplicationCommands(slash, menu))
	require.NoError(t, b.ValidateInteractions())
	require.Error(t, m.RegisterApplicationCommands(slash))
	_, err := b.FindApplicationCommand("inspect")
	require.ErrorContains(t, err, "ambiguous")
	b.EventHandler.HandleInteraction(commandInteraction(b, menu).DiscordInteraction)
	select {
	case got := <-calls:
		require.Equal(t, "menu", got)
	case <-time.After(time.Second):
		t.Fatal("context menu not called")
	}
	require.NoError(t, other.RegisterApplicationCommands(NewSlashCommand(other, "inspect").Handle(func(*discord.DiscordApplicationCommand) error { return nil }).Build()))
	require.Error(t, b.ValidateInteractions())
}

func TestAutocompleteDenialAndFailure(t *testing.T) {
	for _, denied := range []bool{false, true} {
		b, m, s := interactionFixture()
		called := false
		cmd := NewSlashCommand(m, "search").Enabled(!denied).
			AddOption(&discordgo.ApplicationCommandOption{Name: "query", Type: discordgo.ApplicationCommandOptionString}).
			Autocomplete("query", func(*discord.DiscordAutocomplete) error { called = true; return errors.New("backend failed") }).
			Handle(func(*discord.DiscordApplicationCommand) error { return nil }).Build()
		it := commandInteraction(b, cmd)
		it.Interaction.Type = discordgo.InteractionApplicationCommandAutocomplete
		it.Data.Options = []*discordgo.ApplicationCommandInteractionDataOption{{Name: "query", Type: discordgo.ApplicationCommandOptionString, Focused: true, Value: "a"}}
		m.runApplicationCommand(cmd, it)
		require.Equal(t, !denied, called)
		require.Len(t, s.InteractionCalls(), 1)
		response := s.InteractionCalls()[0].Response
		require.Equal(t, discordgo.InteractionApplicationCommandAutocompleteResult, response.Type)
		require.Empty(t, response.Data.Choices)
	}
}
func TestInteractionPolicyForRoutesAndDMs(t *testing.T) {
	b, m, s := interactionFixture()
	b.Config.Set("owner_ids", []string{"owner"})
	policy := InteractionPolicy{Enabled: true, BotOwnerOnly: true, GuildOnly: true}
	it := NewTestMessageComponentInteraction(b, "guild", "test")
	it.Interaction.Member.User.ID = "owner"
	require.NoError(t, m.checkInteraction(policy, it, nil))
	it.Interaction.GuildID = ""
	require.Error(t, m.checkInteraction(policy, it, nil))
	policy.GuildOnly = false
	require.NoError(t, m.checkInteraction(policy, it, nil))
	m.allowDMs = false
	require.Error(t, m.checkInteraction(policy, it, nil))
	m.allowDMs = true
	policy.Cooldown = time.Minute
	policy.CooldownScope = CooldownScopeGuild
	it.Interaction.ChannelID = "dm-one"
	require.NoError(t, m.acquireInteraction(policy, it, "test"))
	require.Error(t, m.acquireInteraction(policy, it, "test"))
	it.Interaction.ChannelID = "dm-two"
	require.NoError(t, m.acquireInteraction(policy, it, "test"))
	other := NewTestModule(b, "other", mio.NewDiscardLogger())
	require.NoError(t, other.acquireInteraction(policy, it, "test"))
	// Both component and modal execution paths use the same permission checks.
	called := false
	component := &ModuleMessageComponent{Name: "test", InteractionPolicy: InteractionPolicy{Enabled: true, BotPermissions: discordgo.PermissionManageMessages}, Handle: func(*discord.DiscordMessageComponent) error { called = true; return nil }}
	m.runMessageComponent(component, &discord.DiscordMessageComponent{DiscordInteraction: NewTestMessageComponentInteraction(b, "guild", "test")})
	modal := &ModuleModalSubmit{Name: "test", InteractionPolicy: InteractionPolicy{Enabled: true, UserPermissions: discordgo.PermissionManageMessages}, Handle: func(*discord.DiscordModalSubmit) error { called = true; return nil }}
	m.runModalSubmit(modal, &discord.DiscordModalSubmit{DiscordInteraction: NewTestModalSubmitInteraction(b, "guild", "test")})
	require.False(t, called)
	require.Len(t, s.InteractionCalls(), 2)
}
func TestInteractionListenerContext(t *testing.T) {
	b, m, s := interactionFixture()
	cmd := NewSlashCommand(m, "test").Handle(func(it *discord.DiscordApplicationCommand) error { return it.Respond("done") }).Build()
	require.NoError(t, m.RegisterApplicationCommands(cmd))
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	stopped := make(chan struct{})
	go func() { defer close(stopped); b.EventHandler.Listen(ctx) }()
	b.Discord.Interactions() <- commandInteraction(b, cmd).DiscordInteraction
	require.Eventually(t, func() bool { return len(s.InteractionCalls()) == 1 }, time.Second, time.Millisecond)
	require.Equal(t, ctx, s.InteractionCalls()[0].Context)
	cancel()
	select {
	case <-stopped:
	case <-time.After(time.Second):
		t.Fatal("listener did not stop")
	}
}
func TestRouteSyntax(t *testing.T) {
	for _, pattern := range []string{"", "a::b", "a:{id}:{id}", "a:x{id}", "a:{}", "a:{id"} {
		require.Error(t, validateRoute(pattern, ""))
	}
	_, ok := matchRoute("a:{id}", "a:")
	require.False(t, ok)
	_, ok = matchRoute("a:{id}", "a:one:two")
	require.False(t, ok)
	require.False(t, routesOverlap("help:{id}", "feedback:{id}"))
	require.True(t, routesOverlap("{kind}:1", "help:{id}"))
}
