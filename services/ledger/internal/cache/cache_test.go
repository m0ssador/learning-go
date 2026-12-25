package cache_test

import (
	"context"
	"net"
	"testing"
	"time"

	tcredis "github.com/testcontainers/testcontainers-go/modules/redis"

	"github.com/m0ssador/learning-go/services/ledger/internal/cache"
	"github.com/redis/go-redis/v9"
)

func TestCacheRoundTripAndUserKeys(t *testing.T) {
	ctx := context.Background()
	container, err := tcredis.Run(ctx, "redis:7-alpine")
	if err != nil {
		t.Skipf("redis container: %v", err)
	}
	t.Cleanup(func() { _ = container.Terminate(context.Background()) })

	addr, err := container.Endpoint(ctx, "")
	if err != nil {
		t.Fatal(err)
	}
	store := cache.OpenOptions(ctx, &redis.Options{Addr: addr})
	t.Cleanup(func() { _ = store.Close() })

	store.Set(ctx, "budgets:{user:1}", `[{"category":"еда"}]`, time.Minute)
	store.Set(ctx, "budgets:{user:2}", `[{"category":"транспорт"}]`, time.Minute)

	got, ok := store.Get(ctx, "budgets:{user:1}")
	if !ok || got != `[{"category":"еда"}]` {
		t.Fatalf("user 1: %q ok=%v", got, ok)
	}
	got, ok = store.Get(ctx, "budgets:{user:2}")
	if !ok || got != `[{"category":"транспорт"}]` {
		t.Fatalf("user 2: %q ok=%v", got, ok)
	}

	store.Bump(ctx, "report:{user:1}:ver")
	version, ok := store.Version(ctx, "report:{user:1}:ver")
	if !ok || version != 1 {
		t.Fatalf("version %d ok=%v", version, ok)
	}
	other, ok := store.Version(ctx, "report:{user:2}:ver")
	if !ok || other != 0 {
		t.Fatalf("other version %d ok=%v", other, ok)
	}
	if _, ok := store.Get(ctx, "budgets:{user:3}"); ok {
		t.Fatal("missing key must miss")
	}

	stats := store.Stats()
	if stats.Hits < 2 || stats.Misses < 1 {
		t.Fatalf("stats %+v", stats)
	}
}

func TestHungRedisFallsBackQuickly(t *testing.T) {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = ln.Close() })
	go func() {
		for {
			conn, err := ln.Accept()
			if err != nil {
				return
			}
			go func() {
				time.Sleep(time.Minute)
				_ = conn.Close()
			}()
		}
	}()

	started := time.Now()
	store := cache.OpenOptions(context.Background(), &redis.Options{Addr: ln.Addr().String()})
	_, ok := store.Get(context.Background(), "budgets:{user:1}")
	elapsed := time.Since(started)
	if ok {
		t.Fatal("hung redis must miss")
	}
	if elapsed > 2*time.Second {
		t.Fatalf("hung redis took %s", elapsed)
	}
}
