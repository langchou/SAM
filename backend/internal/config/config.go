// Package config manages application configuration using YAML files
// with environment variable overrides via koanf.
package config

import (
	"fmt"
	"log/slog"
	"strings"
	"time"

	"github.com/knadh/koanf/parsers/yaml"
	"github.com/knadh/koanf/providers/env"
	"github.com/knadh/koanf/providers/file"
	"github.com/knadh/koanf/v2"
)

// Config holds all application configuration.
type Config struct {
	Server    ServerConfig    `koanf:"server"`
	Database  DatabaseConfig  `koanf:"database"`
	Redis     RedisConfig     `koanf:"redis"`
	Probe     ProbeConfig     `koanf:"probe"`
	Ingest    IngestConfig    `koanf:"ingest"`
	Alert     AlertConfig     `koanf:"alert"`
	Auth      AuthConfig      `koanf:"auth"`
	Retention RetentionConfig `koanf:"retention"`
}

// ServerConfig holds HTTP server configuration.
type ServerConfig struct {
	Port         int           `koanf:"port"`
	ReadTimeout  time.Duration `koanf:"read_timeout"`
	WriteTimeout time.Duration `koanf:"write_timeout"`
}

// DatabaseConfig holds PostgreSQL connection configuration.
type DatabaseConfig struct {
	URL          string `koanf:"url"`
	MaxOpenConns int    `koanf:"max_open_conns"`
	MaxIdleConns int    `koanf:"max_idle_conns"`
}

// RedisConfig holds Redis connection configuration.
type RedisConfig struct {
	URL      string `koanf:"url"`
	PoolSize int    `koanf:"pool_size"`
}

// ProbeConfig holds probe engine configuration.
type ProbeConfig struct {
	WorkerCount     int           `koanf:"worker_count"`
	QueueSize       int           `koanf:"queue_size"`
	DefaultTimeout  time.Duration `koanf:"default_timeout"`
	DefaultInterval time.Duration `koanf:"default_interval"`
}

// IngestConfig holds ingest pipeline configuration.
type IngestConfig struct {
	BatchSize     int           `koanf:"batch_size"`
	FlushInterval time.Duration `koanf:"flush_interval"`
	APIKey        string        `koanf:"api_key"`
}

// RetentionConfig holds data retention policy configuration.
type RetentionConfig struct {
	Enabled  bool          `koanf:"enabled"`
	Period   time.Duration `koanf:"period"`
	Interval time.Duration `koanf:"interval"`
}

// AlertConfig holds alert engine configuration.
type AlertConfig struct {
	EvaluationInterval time.Duration `koanf:"evaluation_interval"`
	DefaultCooldown    time.Duration `koanf:"default_cooldown"`
}

// AuthConfig holds authentication configuration.
type AuthConfig struct {
	JWTSecret      string        `koanf:"jwt_secret"`
	TokenExpiry    time.Duration `koanf:"token_expiry"`
	RefreshExpiry  time.Duration `koanf:"refresh_expiry"`
}

// Load reads configuration from the given YAML file path, then applies
// environment variable overrides with the SAM_ prefix. For example,
// SAM_SERVER_PORT overrides server.port.
func Load(configPath string) (*Config, error) {
	k := koanf.New(".")

	// Load from YAML file if it exists.
	if configPath != "" {
		if err := k.Load(file.Provider(configPath), yaml.Parser()); err != nil {
			slog.Warn("failed to load config file, using defaults", "path", configPath, "error", err)
		}
	}

	// Override with environment variables. SAM_SERVER_PORT -> server.port
	if err := k.Load(env.Provider("SAM_", ".", func(s string) string {
		return strings.Replace(
			strings.ToLower(strings.TrimPrefix(s, "SAM_")),
			"_", ".", -1,
		)
	}), nil); err != nil {
		return nil, fmt.Errorf("loading env config: %w", err)
	}

	cfg := DefaultConfig()
	if err := k.Unmarshal("", cfg); err != nil {
		return nil, fmt.Errorf("unmarshaling config: %w", err)
	}

	return cfg, nil
}

// DefaultConfig returns a Config populated with sensible default values.
func DefaultConfig() *Config {
	return &Config{
		Server: ServerConfig{
			Port:         8080,
			ReadTimeout:  30 * time.Second,
			WriteTimeout: 30 * time.Second,
		},
		Database: DatabaseConfig{
			URL:          "postgres://sam:password@localhost:5432/sam?sslmode=disable",
			MaxOpenConns: 25,
			MaxIdleConns: 5,
		},
		Redis: RedisConfig{
			URL:      "redis://localhost:6379",
			PoolSize: 10,
		},
		Probe: ProbeConfig{
			WorkerCount:     50,
			QueueSize:       1000,
			DefaultTimeout:  10 * time.Second,
			DefaultInterval: 30 * time.Second,
		},
		Ingest: IngestConfig{
			BatchSize:     100,
			FlushInterval: 5 * time.Second,
			APIKey:        "changeme",
		},
		Alert: AlertConfig{
			EvaluationInterval: 10 * time.Second,
			DefaultCooldown:    5 * time.Minute,
		},
		Auth: AuthConfig{
			JWTSecret:     "change-me-in-production",
			TokenExpiry:   24 * time.Hour,
			RefreshExpiry: 168 * time.Hour,
		},
		Retention: RetentionConfig{
			Enabled:  true,
			Period:   30 * 24 * time.Hour, // 30 days
			Interval: 24 * time.Hour,      // run daily
		},
	}
}
