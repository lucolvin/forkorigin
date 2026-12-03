package config

import (
	"os"
	"strconv"
	"time"
)

type Config struct {
	DatabaseURL        string
	RedisURL           string
	GitHubToken        string
	LicenseeURL        string
	ScanInterval       time.Duration
	RescanTTLDays      int
	SeedsPath          string
	WorkerConcurrency  int
	CloneDir           string
	APIAddr            string
	DiscoverEnabled    bool
	DiscoverQuery      string
	DiscoverWindowDays int
	DiscoverInterval   time.Duration
	// How long a repo stays marked "removed" before we re-check whether it has
	// come back (e.g. was private, now public again), and how many to re-check
	// per maintenance cycle. Removed repos rarely return, so this is slow.
	RemovedRecheckDays  int
	RemovedRecheckBatch int
}

func Load() Config {
	return Config{
		DatabaseURL:         env("DATABASE_URL", "postgres://forkorigin:forkorigin@localhost:5432/forkorigin?sslmode=disable"),
		RedisURL:            env("REDIS_URL", "redis://localhost:6379/0"),
		GitHubToken:         env("GITHUB_TOKEN", ""),
		LicenseeURL:         env("LICENSEE_URL", "http://localhost:3000"),
		ScanInterval:        envDuration("SCAN_INTERVAL", 6*time.Hour),
		RescanTTLDays:       envInt("RESCAN_TTL_DAYS", 7),
		SeedsPath:           env("SEEDS_PATH", "seeds/curated.yaml"),
		WorkerConcurrency:   envInt("WORKER_CONCURRENCY", 2),
		CloneDir:            env("CLONE_DIR", "/tmp/clones"),
		APIAddr:             env("API_ADDR", ":8080"),
		DiscoverEnabled:     envBool("DISCOVER_ENABLED", true),
		DiscoverQuery:       env("DISCOVER_QUERY", "stars:>100"),
		DiscoverWindowDays:  envInt("DISCOVER_WINDOW_DAYS", 7),
		DiscoverInterval:    envDuration("DISCOVER_INTERVAL", 2*time.Minute),
		RemovedRecheckDays:  envInt("REMOVED_RECHECK_DAYS", 30),
		RemovedRecheckBatch: envInt("REMOVED_RECHECK_BATCH", 200),
	}
}

func envBool(key string, fallback bool) bool {
	if v := os.Getenv(key); v != "" {
		if b, err := strconv.ParseBool(v); err == nil {
			return b
		}
	}
	return fallback
}

func env(key, fallback string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return fallback
}

func envInt(key string, fallback int) int {
	if v := os.Getenv(key); v != "" {
		if n, err := strconv.Atoi(v); err == nil {
			return n
		}
	}
	return fallback
}

func envDuration(key string, fallback time.Duration) time.Duration {
	if v := os.Getenv(key); v != "" {
		if d, err := time.ParseDuration(v); err == nil {
			return d
		}
	}
	return fallback
}
