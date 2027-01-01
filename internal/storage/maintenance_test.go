package storage

import (
	"context"
	"errors"
	"testing"
	"time"
)

func TestMaintenanceConfiguration(t *testing.T) {
	for _, name := range []string{"STORAGE_RETENTION", "STORAGE_CLEANUP_INTERVAL", "STORAGE_CLEANUP_TIMEOUT"} {
		t.Setenv(name, "")
	}
	config, err := MaintenanceFromEnv()
	if err != nil || config.Retention != 24*time.Hour || config.Interval != time.Hour || config.Timeout != 30*time.Second {
		t.Fatal(config, err)
	}
	for _, name := range []string{"STORAGE_RETENTION", "STORAGE_CLEANUP_INTERVAL", "STORAGE_CLEANUP_TIMEOUT"} {
		for _, value := range []string{"0s", "-1h", "invalid"} {
			t.Setenv(name, value)
			if _, err := MaintenanceFromEnv(); err == nil {
				t.Fatalf("accepted %s=%s", name, value)
			}
		}
		t.Setenv(name, "2m")
	}
	config, err = MaintenanceFromEnv()
	if err != nil || config.Retention != 2*time.Minute || config.Interval != 2*time.Minute || config.Timeout != 2*time.Minute {
		t.Fatal(config, err)
	}
}

func TestMaintenanceSkipsCanceledStartup(t *testing.T) {
	store := newStore(t)
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	store.Maintain(ctx, MaintenanceConfig{time.Second, time.Second, time.Second}, &references{}, func(int, error) {
		t.Fatal("maintenance ran after cancellation")
	})
}

func TestMaintenanceRetriesOnStartupAndStops(t *testing.T) {
	store := newStore(t)
	save(t, store, "orphan")
	guard := &references{protected: map[string]bool{}, err: errors.New("unknown database outcome")}
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	done := make(chan struct{})
	calls := 0
	go func() {
		defer close(done)
		store.Maintain(ctx, MaintenanceConfig{time.Nanosecond, 5 * time.Millisecond, time.Second}, guard, func(n int, err error) {
			calls++
			if calls == 1 {
				if err == nil || n != 0 {
					t.Error(n, err)
				}
				guard.err = nil
				return
			}
			if err != nil || n != 1 {
				t.Error(n, err)
			}
			cancel()
		})
	}()
	select {
	case <-done:
	case <-time.After(2 * time.Second):
		t.Fatal("maintenance failed to retry/stop")
	}
	if calls != 2 {
		t.Fatal(calls)
	}
}
