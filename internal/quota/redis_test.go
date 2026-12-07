package quota

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/redis/go-redis/v9"
)

func TestRedisBackendFailsClosedWhenUnavailable(t *testing.T) {
	t.Parallel()
	client := redis.NewClient(&redis.Options{
		Addr:         "127.0.0.1:1",
		DialTimeout:  100 * time.Millisecond,
		ReadTimeout:  100 * time.Millisecond,
		WriteTimeout: 100 * time.Millisecond,
		MaxRetries:   0,
	})
	defer client.Close()
	limiter := NewRedis(client)
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()

	if _, err := limiter.Acquire(ctx, RequestLimit{
		TenantID: "ten_test", AccessKeyID: "key_test", RequestID: "req_test",
		Month: "2026-12", RPMLimit: 10, ConcurrencyLimit: 1, ReserveMicros: 1,
	}); !errors.Is(err, ErrUnavailable) {
		t.Fatalf("expected ErrUnavailable from Acquire, got %v", err)
	}
	ok, err := limiter.Allow(ctx, "login", "test@example.com", 1, time.Minute)
	if ok || !errors.Is(err, ErrUnavailable) {
		t.Fatalf("expected fail-closed Allow, got ok=%v err=%v", ok, err)
	}
}
