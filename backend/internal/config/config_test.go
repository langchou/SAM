package config_test

import (
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/jonty/sam/internal/config"
)

func TestDefaultConfig(t *testing.T) {
	cfg := config.DefaultConfig()

	assert.Equal(t, 8080, cfg.Server.Port)
	assert.Equal(t, 30*time.Second, cfg.Server.ReadTimeout)
	assert.Equal(t, 30*time.Second, cfg.Server.WriteTimeout)
	assert.Equal(t, 25, cfg.Database.MaxOpenConns)
	assert.Equal(t, 5, cfg.Database.MaxIdleConns)
	assert.Equal(t, 10, cfg.Redis.PoolSize)
	assert.Equal(t, 50, cfg.Probe.WorkerCount)
	assert.Equal(t, 1000, cfg.Probe.QueueSize)
	assert.Equal(t, 10*time.Second, cfg.Probe.DefaultTimeout)
	assert.Equal(t, 30*time.Second, cfg.Probe.DefaultInterval)
	assert.Equal(t, 100, cfg.Ingest.BatchSize)
	assert.Equal(t, 5*time.Second, cfg.Ingest.FlushInterval)
	assert.Equal(t, "changeme", cfg.Ingest.APIKey)
	assert.Equal(t, 10*time.Second, cfg.Alert.EvaluationInterval)
	assert.Equal(t, 5*time.Minute, cfg.Alert.DefaultCooldown)
	assert.Equal(t, 24*time.Hour, cfg.Auth.TokenExpiry)
	assert.Equal(t, 168*time.Hour, cfg.Auth.RefreshExpiry)
	assert.True(t, cfg.Retention.Enabled)
	assert.Equal(t, 30*24*time.Hour, cfg.Retention.Period)
	assert.Equal(t, 24*time.Hour, cfg.Retention.Interval)
}

func TestLoad_NonExistentFile(t *testing.T) {
	cfg, err := config.Load("/tmp/nonexistent-config.yaml")
	require.NoError(t, err)
	// Should fall back to defaults.
	assert.Equal(t, 8080, cfg.Server.Port)
}

func TestLoad_EmptyPath(t *testing.T) {
	cfg, err := config.Load("")
	require.NoError(t, err)
	assert.Equal(t, 8080, cfg.Server.Port)
}

func TestLoad_YAMLFile(t *testing.T) {
	tmpDir := t.TempDir()
	configPath := filepath.Join(tmpDir, "config.yaml")

	yamlContent := `
server:
  port: 9090
database:
  url: postgres://test:test@localhost:5432/testdb
  max_open_conns: 10
`
	err := os.WriteFile(configPath, []byte(yamlContent), 0644)
	require.NoError(t, err)

	cfg, err := config.Load(configPath)
	require.NoError(t, err)

	assert.Equal(t, 9090, cfg.Server.Port)
	assert.Equal(t, "postgres://test:test@localhost:5432/testdb", cfg.Database.URL)
	assert.Equal(t, 10, cfg.Database.MaxOpenConns)
	// Other values should be defaults.
	assert.Equal(t, 50, cfg.Probe.WorkerCount)
}

func TestLoad_EnvOverride(t *testing.T) {
	t.Setenv("SAM_SERVER_PORT", "3000")
	t.Setenv("SAM_DATABASE_URL", "postgres://env:env@envhost:5432/envdb")

	cfg, err := config.Load("")
	require.NoError(t, err)

	assert.Equal(t, 3000, cfg.Server.Port)
	assert.Equal(t, "postgres://env:env@envhost:5432/envdb", cfg.Database.URL)
}
