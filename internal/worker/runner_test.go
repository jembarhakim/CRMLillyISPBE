package worker

import (
	"context"
	"errors"
	"testing"
	"time"
)

func TestRunWithRetrySucceedsAfterTransientFailures(t *testing.T) {
	calls := 0
	summary, attempts, err := RunWithRetry(context.Background(), 2, time.Millisecond, func(_ context.Context) (string, error) {
		calls++
		if calls < 3 {
			return "", errors.New("temporary error")
		}
		return "ok", nil
	})
	if err != nil {
		t.Fatalf("expected success on 3rd attempt, got err=%v", err)
	}
	if summary != "ok" || attempts != 3 {
		t.Fatalf("got summary=%q attempts=%d, want ok / 3", summary, attempts)
	}
}

func TestRunWithRetryStopsAfterMaxRetries(t *testing.T) {
	_, attempts, err := RunWithRetry(context.Background(), 2, time.Millisecond, func(_ context.Context) (string, error) {
		return "", errors.New("permanent failure")
	})
	if err == nil {
		t.Fatalf("expected error after exhausting retries")
	}
	if attempts != 3 {
		t.Fatalf("expected 3 attempts (1 initial + 2 retries), got %d", attempts)
	}
}
