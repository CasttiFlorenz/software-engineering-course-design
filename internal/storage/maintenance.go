package storage

import (
	"context"
	"fmt"
	"os"
	"time"
)

type MaintenanceConfig struct {
	Retention time.Duration
	Interval  time.Duration
	Timeout   time.Duration
}

// MaintenanceFromEnv accepts Go durations. Retention must be positive so a
// newly returned file has a grace period before the submission service claims it.
func MaintenanceFromEnv() (MaintenanceConfig, error) {
	config := MaintenanceConfig{24 * time.Hour, time.Hour, 30 * time.Second}
	for _, field := range []struct {
		name   string
		target *time.Duration
	}{
		{"STORAGE_RETENTION", &config.Retention},
		{"STORAGE_CLEANUP_INTERVAL", &config.Interval},
		{"STORAGE_CLEANUP_TIMEOUT", &config.Timeout},
	} {
		if value := os.Getenv(field.name); value != "" {
			duration, err := time.ParseDuration(value)
			if err != nil || duration <= 0 {
				return MaintenanceConfig{}, fmt.Errorf("%s 必须是正时长", field.name)
			}
			*field.target = duration
		}
	}
	return config, nil
}

// Maintain rechecks old candidates on startup and each interval. A database
// failure preserves content and is retried on the next tick, never bypassed.
func (s *Store) Maintain(ctx context.Context, config MaintenanceConfig, guard ReferenceGuard, report func(int, error)) {
	if config.Retention <= 0 || config.Interval <= 0 || config.Timeout <= 0 || guard == nil {
		return
	}
	run := func() {
		// A pending tick can win the select even after cancellation.
		if ctx.Err() != nil {
			return
		}
		cycle, cancel := context.WithTimeout(ctx, config.Timeout)
		defer cancel()
		n, err := s.Cleanup(cycle, time.Now().Add(-config.Retention), guard)
		if report != nil {
			report(n, err)
		}
	}
	run()
	ticker := time.NewTicker(config.Interval)
	defer ticker.Stop()
	for ctx.Err() == nil {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			run()
		}
	}
}
