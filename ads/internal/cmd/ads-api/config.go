package main

import (
	"os"
	"strconv"
	"time"

	"github.mpi-internal.com/leboncoin/backend-hiring-assessment/common/middleware"
)

// Config holds everything the API needs to start.
type Config struct {
	// HTTPAddr is the address the API listens on, for example ":8080".
	HTTPAddr string
	// DatabaseURL is the PostgreSQL connection string.
	DatabaseURL string
	// DBMaxOpenConns and DBMaxIdleConns size the database connection pool.
	DBMaxOpenConns int
	DBMaxIdleConns int
	// MigrateOnStart applies the pending schema migrations when the API starts.
	MigrateOnStart bool
	// SeedData loads sample ads into an empty database. For local development only.
	SeedData bool
	// IdentityURL is the base URL of the identity service.
	IdentityURL string
	// IdentityTimeout bounds every call to the identity service.
	IdentityTimeout time.Duration
	// UserCacheTTL is how long a user fetched from the identity service is kept in memory.
	UserCacheTTL time.Duration
	// RateLimitRPS and RateLimitBurst limit the requests of each client IP. A zero RateLimitRPS disables the limit.
	RateLimitRPS   float64
	RateLimitBurst int
	// CORSAllowedOrigins lists the browser origins allowed to call the API (comma separated). Empty means same-origin only.
	CORSAllowedOrigins []string
	// TrustedProxies lists the networks (CIDR, comma separated) whose X-Forwarded-For header is believed when rate limiting.
	TrustedProxies []string
	// TLSCertFile and TLSKeyFile enable HTTPS. Leave them empty behind a load balancer that terminates TLS.
	TLSCertFile string
	TLSKeyFile  string
	// MetricsAddr is where Prometheus metrics are served, for example ":9090". It must not be exposed publicly. Empty disables the endpoint.
	MetricsAddr string
	// PurgeInterval is how often expired quota logs and import records are deleted.
	PurgeInterval time.Duration
	// ImportKeyRetention is how long the result of an import stays replayable through its Idempotency-Key.
	ImportKeyRetention time.Duration
	// DeletedAdRetention is how long a deleted ad is kept, hidden, before being removed for good.
	DeletedAdRetention time.Duration
}

// Load reads the configuration from the environment.
func Load() Config {
	return Config{
		HTTPAddr:           text("HTTP_ADDR", ":8080"),
		DatabaseURL:        text("DATABASE_URL", "postgres://ads:ads@localhost:5432/ads?sslmode=disable"),
		MigrateOnStart:     boolean("MIGRATE_ON_START", true),
		SeedData:           boolean("SEED_DATA", false),
		DBMaxOpenConns:     integer("DB_MAX_OPEN_CONNS", 10),
		DBMaxIdleConns:     integer("DB_MAX_IDLE_CONNS", 5),
		IdentityURL:        text("IDENTITY_URL", "http://localhost:8081"),
		IdentityTimeout:    duration("IDENTITY_TIMEOUT", 2*time.Second),
		UserCacheTTL:       duration("USER_CACHE_TTL", 5*time.Minute),
		RateLimitRPS:       float("RATE_LIMIT_RPS", 50),
		RateLimitBurst:     integer("RATE_LIMIT_BURST", 100),
		CORSAllowedOrigins: middleware.SplitList(os.Getenv("CORS_ALLOWED_ORIGINS")),
		TrustedProxies:     middleware.SplitList(os.Getenv("RATE_LIMIT_TRUSTED_PROXIES")),
		TLSCertFile:        text("TLS_CERT_FILE", ""),
		TLSKeyFile:         text("TLS_KEY_FILE", ""),
		MetricsAddr:        text("METRICS_ADDR", ":9090"),
		PurgeInterval:      duration("PURGE_INTERVAL", time.Hour),
		ImportKeyRetention: duration("IMPORT_KEY_RETENTION", 7*24*time.Hour),
		DeletedAdRetention: duration("DELETED_AD_RETENTION", 30*24*time.Hour),
	}
}

func text(name, fallback string) string {
	if value := os.Getenv(name); value != "" {
		return value
	}

	return fallback
}

func duration(name string, fallback time.Duration) time.Duration {
	value, err := time.ParseDuration(os.Getenv(name))
	if err != nil {
		return fallback
	}

	return value
}

func integer(name string, fallback int) int {
	value, err := strconv.Atoi(os.Getenv(name))
	if err != nil {
		return fallback
	}

	return value
}

func boolean(name string, fallback bool) bool {
	value, err := strconv.ParseBool(os.Getenv(name))
	if err != nil {
		return fallback
	}

	return value
}

func float(name string, fallback float64) float64 {
	value, err := strconv.ParseFloat(os.Getenv(name), 64)
	if err != nil {
		return fallback
	}

	return value
}
