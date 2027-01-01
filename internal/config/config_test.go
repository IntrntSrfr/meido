package config

import (
	"net/url"
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/require"
)

func configFile(t *testing.T, data string) string {
	t.Helper()
	for _, key := range []string{
		"DISCORD_TOKEN", "DATABASE_URL",
		"DB_HOST", "DB_PORT", "DB_NAME", "DB_USER", "DB_PASSWORD",
	} {
		t.Setenv(key, "")
		require.NoError(t, os.Unsetenv(key))
	}

	path := filepath.Join(t.TempDir(), "config.json")
	require.NoError(t, os.WriteFile(path, []byte(data), 0600))
	return path
}

func TestLoad(t *testing.T) {
	path := configFile(t, `{
		"token": "test",
		"shards": 3,
		"owner_ids": ["1"],
		"dm_log_channels": ["2"],
		"excluded_modules": ["fishing"],
		"youtube_key": "youtube",
		"open_weather_api_key": "weather",
		"db_url": "postgres://localhost/meido",
		"connection_string": "dbname=legacy",
		"owo_token": "unused"
	}`)

	cfg, err := Load(path)
	require.NoError(t, err)
	require.Equal(t, "test", cfg.Token)
	require.Equal(t, 3, cfg.Shards)
	require.Equal(t, []string{"1"}, cfg.OwnerIDs)
	require.Equal(t, []string{"2"}, cfg.DMLogChannels)
	require.Equal(t, []string{"fishing"}, cfg.ExcludedModules)
	require.Equal(t, "youtube", cfg.YouTubeKey)
	require.Equal(t, "weather", cfg.OpenWeatherKey)
	require.Equal(t, "postgres://localhost/meido", cfg.DatabaseURL)
}

func TestLoadLegacyConnectionString(t *testing.T) {
	path := configFile(t, `{"token":"test", "connection_string":"dbname=legacy"}`)
	cfg, err := Load(path)
	require.NoError(t, err)
	require.Equal(t, 1, cfg.Shards)
	require.Equal(t, "dbname=legacy", cfg.DatabaseURL)
}

func TestLoadEnv(t *testing.T) {
	path := configFile(t, `{"token":"file", "db_url":"postgres://localhost/file"}`)
	t.Setenv("DISCORD_TOKEN", "env")
	t.Setenv("DB_HOST", "db")

	_, err := Load(path)
	require.ErrorContains(t, err, "must be set together")

	t.Setenv("DB_PORT", "5432")
	t.Setenv("DB_NAME", "meido")
	t.Setenv("DB_USER", "user")
	t.Setenv("DB_PASSWORD", "a b@c:/?#")
	cfg, err := Load(path)
	require.NoError(t, err)
	require.Equal(t, "env", cfg.Token)

	db, err := url.Parse(cfg.DatabaseURL)
	require.NoError(t, err)
	require.Equal(t, "db:5432", db.Host)
	require.Equal(t, "/meido", db.Path)
	require.Equal(t, "user", db.User.Username())
	password, ok := db.User.Password()
	require.True(t, ok)
	require.Equal(t, "a b@c:/?#", password)
	require.Equal(t, "disable", db.Query().Get("sslmode"))

	t.Setenv("DB_PORT", "65536")
	_, err = Load(path)
	require.ErrorContains(t, err, "DB_PORT")

	t.Setenv("DATABASE_URL", "postgres://db/override")
	cfg, err = Load(path)
	require.NoError(t, err)
	require.Equal(t, "postgres://db/override", cfg.DatabaseURL)
}

func TestLoadInvalidConfig(t *testing.T) {
	for _, tc := range []struct {
		name string
		data string
		want string
	}{
		{"malformed JSON", "{", "decode"},
		{"wrong type", `{"shards":"one"}`, "decode"},
		{"missing token", `{}`, "token"},
		{"blank token", `{"token":"  "}`, "token"},
		{"invalid shards", `{"token":"test","shards":0}`, "shards"},
		{"missing database", `{"token":"test"}`, "database URL"},
		{"bad database", `{"token":"test","db_url":"postgres://secret@host:bad"}`, "invalid PostgreSQL"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			cfg, err := Load(configFile(t, tc.data))
			require.Nil(t, cfg)
			require.ErrorContains(t, err, tc.want)
			require.NotContains(t, err.Error(), "secret")
		})
	}
}
