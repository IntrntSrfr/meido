package discord

// CacheConfig replaces these DiscordGo state settings on every shard.
// Zero disables message history and all listed tracking flags. Other
// DiscordGo settings (such as thread tracking) are left unchanged.
type CacheConfig struct {
	MaxMessageCount                          int
	TrackMembers, TrackPresences, TrackVoice bool
	TrackRoles, TrackChannels                bool
}

// WithCacheConfig configures state before the gateway connects.
func WithCacheConfig(cfg CacheConfig) Option {
	return func(d *Discord) { d.SetCacheConfig(cfg) }
}

// SetCacheConfig must be called before Run. It does not purge existing state.
func (d *Discord) SetCacheConfig(cfg CacheConfig) {
	for _, sess := range d.Sessions {
		s := sess.State()
		s.MaxMessageCount = max(0, cfg.MaxMessageCount)
		s.TrackMembers = cfg.TrackMembers
		s.TrackPresences = cfg.TrackPresences
		s.TrackVoice = cfg.TrackVoice
		s.TrackRoles = cfg.TrackRoles
		s.TrackChannels = cfg.TrackChannels
	}
}
