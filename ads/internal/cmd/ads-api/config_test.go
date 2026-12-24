package main

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
)

func TestLoadDefaults(t *testing.T) {
	cfg := Load()

	assert.Equal(t, ":8080", cfg.HTTPAddr)
	assert.Equal(t, 10, cfg.DBMaxOpenConns)
	assert.True(t, cfg.MigrateOnStart)
	assert.False(t, cfg.SeedData, "sample data is never loaded unless asked")
	assert.Equal(t, 2*time.Second, cfg.IdentityTimeout)
	assert.Equal(t, 5*time.Minute, cfg.UserCacheTTL)
	assert.InDelta(t, 50, cfg.RateLimitRPS, 0)
	assert.Equal(t, 100, cfg.RateLimitBurst)
	assert.Equal(t, ":9090", cfg.MetricsAddr)
	assert.Equal(t, time.Hour, cfg.PurgeInterval)
	assert.Equal(t, 7*24*time.Hour, cfg.ImportKeyRetention)
	assert.Equal(t, 30*24*time.Hour, cfg.DeletedAdRetention)
	assert.Empty(t, cfg.CORSAllowedOrigins)
	assert.Empty(t, cfg.TrustedProxies)
	assert.Empty(t, cfg.TLSCertFile)
}

func TestLoadFromEnvironment(t *testing.T) {
	t.Setenv("HTTP_ADDR", ":9999")
	t.Setenv("DB_MAX_OPEN_CONNS", "42")
	t.Setenv("SEED_DATA", "true")
	t.Setenv("MIGRATE_ON_START", "false")
	t.Setenv("USER_CACHE_TTL", "90s")
	t.Setenv("RATE_LIMIT_RPS", "2.5")
	t.Setenv("CORS_ALLOWED_ORIGINS", "https://a.example, https://b.example")
	t.Setenv("RATE_LIMIT_TRUSTED_PROXIES", "10.0.0.0/8")
	t.Setenv("TLS_CERT_FILE", "/tls/cert.pem")
	t.Setenv("METRICS_ADDR", "")

	cfg := Load()

	assert.Equal(t, ":9999", cfg.HTTPAddr)
	assert.Equal(t, 42, cfg.DBMaxOpenConns)
	assert.True(t, cfg.SeedData)
	assert.False(t, cfg.MigrateOnStart)
	assert.Equal(t, 90*time.Second, cfg.UserCacheTTL)
	assert.InDelta(t, 2.5, cfg.RateLimitRPS, 0)
	assert.Equal(t, []string{"https://a.example", "https://b.example"}, cfg.CORSAllowedOrigins)
	assert.Equal(t, []string{"10.0.0.0/8"}, cfg.TrustedProxies)
	assert.Equal(t, "/tls/cert.pem", cfg.TLSCertFile)
	assert.Equal(t, ":9090", cfg.MetricsAddr, "an empty value falls back to the default")
}

func TestLoadIgnoresMalformedValues(t *testing.T) {
	t.Setenv("DB_MAX_OPEN_CONNS", "many")
	t.Setenv("SEED_DATA", "maybe")
	t.Setenv("USER_CACHE_TTL", "soon")
	t.Setenv("RATE_LIMIT_RPS", "fast")

	cfg := Load()

	assert.Equal(t, 10, cfg.DBMaxOpenConns)
	assert.False(t, cfg.SeedData)
	assert.Equal(t, 5*time.Minute, cfg.UserCacheTTL)
	assert.InDelta(t, 50, cfg.RateLimitRPS, 0)
}
