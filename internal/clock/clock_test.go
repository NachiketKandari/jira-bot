package clock

import (
	"context"
	"errors"
	"testing"
	"time"
)

func TestRealClockNow(t *testing.T) {
	before := time.Now()
	got := RealClock{}.Now()
	after := time.Now()
	if got.Before(before) || got.After(after) {
		t.Fatalf("RealClock.Now() = %v, want between %v and %v", got, before, after)
	}
}

func TestRealSleeperWaits(t *testing.T) {
	start := time.Now()
	if err := (RealSleeper{}).Sleep(context.Background(), 5*time.Millisecond); err != nil {
		t.Fatalf("Sleep returned error: %v", err)
	}
	if elapsed := time.Since(start); elapsed < 5*time.Millisecond {
		t.Fatalf("Sleep returned too early after %v", elapsed)
	}
}

func TestRealSleeperCancel(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	start := time.Now()
	err := (RealSleeper{}).Sleep(ctx, time.Hour)
	if !errors.Is(err, context.Canceled) {
		t.Fatalf("Sleep error = %v, want context.Canceled", err)
	}
	if elapsed := time.Since(start); elapsed > time.Second {
		t.Fatalf("cancelled sleep took too long: %v", elapsed)
	}
}

func TestRealSleeperDeadline(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Millisecond)
	defer cancel()
	err := (RealSleeper{}).Sleep(ctx, time.Hour)
	if !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("Sleep error = %v, want context.DeadlineExceeded", err)
	}
}

func TestRealSleeperNonPositiveDuration(t *testing.T) {
	if err := (RealSleeper{}).Sleep(context.Background(), 0); err != nil {
		t.Fatalf("Sleep(0) returned error: %v", err)
	}
	if err := (RealSleeper{}).Sleep(context.Background(), -time.Second); err != nil {
		t.Fatalf("Sleep(-1s) returned error: %v", err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if err := (RealSleeper{}).Sleep(ctx, 0); !errors.Is(err, context.Canceled) {
		t.Fatalf("Sleep(0, cancelled) = %v, want context.Canceled", err)
	}
}
