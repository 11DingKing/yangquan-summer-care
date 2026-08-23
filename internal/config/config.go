package config

import (
	"errors"
	"fmt"
	"os"
	"strconv"
	"strings"
	"time"
)

type Config struct {
	Address         string
	DatabasePath    string
	SessionTTL      time.Duration
	WorkerPoll      time.Duration
	WorkerLease     time.Duration
	ShutdownTimeout time.Duration
	WorkerBatch     int
}

func Load() (Config, error) {
	cfg := Config{
		Address:         env("CARE_ADDR", ":8080"),
		DatabasePath:    env("CARE_DB_PATH", "./data/summer-care.db"),
		SessionTTL:      duration("CARE_SESSION_TTL", 8*time.Hour),
		WorkerPoll:      duration("CARE_WORKER_POLL", 2*time.Second),
		WorkerLease:     duration("CARE_WORKER_LEASE", 30*time.Second),
		ShutdownTimeout: duration("CARE_SHUTDOWN_TIMEOUT", 10*time.Second),
		WorkerBatch:     integer("CARE_WORKER_BATCH", 10),
	}
	if err := cfg.Validate(); err != nil {
		return Config{}, err
	}
	return cfg, nil
}

func (c Config) Validate() error {
	var problems []string
	if strings.TrimSpace(c.Address) == "" {
		problems = append(problems, "CARE_ADDR is required")
	}
	if strings.TrimSpace(c.DatabasePath) == "" {
		problems = append(problems, "CARE_DB_PATH is required")
	}
	if c.SessionTTL <= 0 {
		problems = append(problems, "CARE_SESSION_TTL must be positive")
	}
	if c.WorkerPoll <= 0 || c.WorkerLease <= 0 {
		problems = append(problems, "worker durations must be positive")
	}
	if c.WorkerLease <= c.WorkerPoll {
		problems = append(problems, "worker lease must exceed poll interval")
	}
	if c.ShutdownTimeout <= 0 {
		problems = append(problems, "shutdown timeout must be positive")
	}
	if c.WorkerBatch < 1 || c.WorkerBatch > 100 {
		problems = append(problems, "worker batch must be between 1 and 100")
	}
	return errors.Join(stringsToErrors(problems)...)
}

func env(name, fallback string) string {
	if value, ok := os.LookupEnv(name); ok {
		return value
	}
	return fallback
}

func duration(name string, fallback time.Duration) time.Duration {
	value, ok := os.LookupEnv(name)
	if !ok {
		return fallback
	}
	parsed, err := time.ParseDuration(value)
	if err != nil {
		return 0
	}
	return parsed
}

func integer(name string, fallback int) int {
	value, ok := os.LookupEnv(name)
	if !ok {
		return fallback
	}
	parsed, err := strconv.Atoi(value)
	if err != nil {
		return 0
	}
	return parsed
}

func stringsToErrors(values []string) []error {
	errs := make([]error, 0, len(values))
	for _, value := range values {
		errs = append(errs, fmt.Errorf("configuration: %s", value))
	}
	return errs
}
