package config

import (
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"net/url"
	"os"
	"strconv"
	"strings"

	"github.com/intrntsrfr/meido/pkg/mio"
	"github.com/lib/pq"
)

type Config struct {
	mio.BotConfig

	DatabaseURL     string   `json:"db_url"`
	DMLogChannels   []string `json:"dm_log_channels"`
	ExcludedModules []string `json:"excluded_modules"`

	YouTubeKey     string `json:"youtube_key"`
	OpenWeatherKey string `json:"open_weather_api_key"`
}

func Load(path string) (*Config, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}

	var file struct {
		Config
		ConnectionString string `json:"connection_string"`
	}
	file.Shards = 1
	if err := json.Unmarshal(data, &file); err != nil {
		return nil, fmt.Errorf("decode %s: %w", path, err)
	}

	if file.DatabaseURL == "" {
		file.DatabaseURL = file.ConnectionString
	}
	if err := file.loadEnv(); err != nil {
		return nil, err
	}
	if err := file.Validate(); err != nil {
		return nil, err
	}
	return &file.Config, nil
}

func (c *Config) loadEnv() error {
	if token, ok := os.LookupEnv("DISCORD_TOKEN"); ok {
		c.Token = token
	}
	if db, ok := os.LookupEnv("DATABASE_URL"); ok {
		c.DatabaseURL = db
		return nil
	}

	host := os.Getenv("DB_HOST")
	port := os.Getenv("DB_PORT")
	name := os.Getenv("DB_NAME")
	user := os.Getenv("DB_USER")
	password := os.Getenv("DB_PASSWORD")

	if host == "" && port == "" && name == "" && user == "" && password == "" {
		return nil
	}
	if host == "" || port == "" || name == "" || user == "" || password == "" {
		return errors.New("DB_HOST, DB_PORT, DB_NAME, DB_USER and DB_PASSWORD must be set together")
	}
	if n, err := strconv.ParseUint(port, 10, 16); err != nil || n == 0 {
		return errors.New("DB_PORT must be between 1 and 65535")
	}

	db := url.URL{
		Scheme:   "postgres",
		User:     url.UserPassword(user, password),
		Host:     net.JoinHostPort(host, port),
		Path:     "/" + name,
		RawQuery: "sslmode=disable",
	}
	c.DatabaseURL = db.String()
	return nil
}

func (c Config) Validate() error {
	if err := c.BotConfig.Validate(); err != nil {
		return err
	}

	if strings.TrimSpace(c.DatabaseURL) == "" {
		return errors.New("database URL is required")
	}
	if _, err := pq.NewConfig(c.DatabaseURL); err != nil {
		// Driver errors can contain credentials.
		return errors.New("invalid PostgreSQL connection string")
	}
	return nil
}
