package utils

import (
	"errors"
	"testing"
	"time"
)

func TestTelegramRetryWaitRetryAfter(t *testing.T) {
	wait, ok := telegramRetryWait(errors.New("Too Many Requests: retry after 23"), 1)
	if !ok {
		t.Fatal("expected retryable rate limit error")
	}
	// honor retry-after plus one second cushion
	if wait != 24*time.Second {
		t.Fatalf("wait = %v, want 24s", wait)
	}
}

func TestTelegramRetryWaitCapsLongRetryAfter(t *testing.T) {
	wait, ok := telegramRetryWait(errors.New("Too Many Requests: retry after 120"), 1)
	if !ok {
		t.Fatal("expected retryable rate limit error")
	}
	if wait != uploadMaxWait {
		t.Fatalf("wait = %v, want %v", wait, uploadMaxWait)
	}
}

func TestTelegramRetryWaitNonRetryable(t *testing.T) {
	wait, ok := telegramRetryWait(errors.New("Bad Request: chat not found"), 1)
	if ok {
		t.Fatalf("expected non-retryable, wait=%v", wait)
	}
}

func TestTelegramRetryWaitBackoff(t *testing.T) {
	wait, ok := telegramRetryWait(errors.New("Post \"https://api.telegram.org\": EOF"), 3)
	if !ok {
		t.Fatal("expected retryable network error")
	}
	want := uploadBaseWait * time.Duration(1<<2) // attempt 3 => 8s
	if wait != want {
		t.Fatalf("wait = %v, want %v", wait, want)
	}
}