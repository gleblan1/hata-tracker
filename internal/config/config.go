package config

import (
	"fmt"
	"os"
	"strconv"
	"time"
)

type Config struct {
	BotToken         string
	DatabasePath     string
	PollInterval     time.Duration
	MaxListingAge    time.Duration
	MaxAlertsPerTick int
	ReappearAfter    time.Duration
}

func Load() (Config, error) {
	token := os.Getenv("BOT_TOKEN")
	if token == "" {
		return Config{}, fmt.Errorf("BOT_TOKEN is required")
	}

	dbPath := os.Getenv("DATABASE_PATH")
	if dbPath == "" {
		dbPath = "hata.db"
	}

	interval := 75 * time.Second
	if v := os.Getenv("POLL_INTERVAL_SEC"); v != "" {
		sec, err := strconv.Atoi(v)
		if err != nil || sec < 15 {
			return Config{}, fmt.Errorf("invalid POLL_INTERVAL_SEC: %q", v)
		}
		interval = time.Duration(sec) * time.Second
	}

	maxAge := 15 * time.Minute
	if v := os.Getenv("MAX_LISTING_AGE_MIN"); v != "" {
		min, err := strconv.Atoi(v)
		if err != nil || min < 1 {
			return Config{}, fmt.Errorf("invalid MAX_LISTING_AGE_MIN: %q", v)
		}
		maxAge = time.Duration(min) * time.Minute
	}

	maxAlerts := 5
	if v := os.Getenv("MAX_ALERTS_PER_TICK"); v != "" {
		n, err := strconv.Atoi(v)
		if err != nil || n < 1 {
			return Config{}, fmt.Errorf("invalid MAX_ALERTS_PER_TICK: %q", v)
		}
		maxAlerts = n
	}

	reappear := 3 * time.Hour
	if v := os.Getenv("REAPPEAR_AFTER_MIN"); v != "" {
		min, err := strconv.Atoi(v)
		if err != nil || min < 30 {
			return Config{}, fmt.Errorf("invalid REAPPEAR_AFTER_MIN: %q (min 30)", v)
		}
		reappear = time.Duration(min) * time.Minute
	}

	return Config{
		BotToken:         token,
		DatabasePath:     dbPath,
		PollInterval:     interval,
		MaxListingAge:    maxAge,
		MaxAlertsPerTick: maxAlerts,
		ReappearAfter:    reappear,
	}, nil
}
