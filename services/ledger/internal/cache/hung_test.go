package cache

import (
	"context"
	"net"
	"testing"
	"time"

	"github.com/redis/go-redis/v9"
)

func TestHungRedisCommandMissesQuickly(t *testing.T) {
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

	opts := &redis.Options{Addr: ln.Addr().String()}
	applyLimits(opts)
	store := &Store{client: redis.NewClient(opts)}
	t.Cleanup(func() { _ = store.Close() })

	started := time.Now()
	_, ok := store.Get(context.Background(), "budgets:{user:1}")
	elapsed := time.Since(started)
	if ok {
		t.Fatal("hung redis must miss")
	}
	if elapsed > 2*time.Second {
		t.Fatalf("hung redis took %s", elapsed)
	}
	if store.Stats().Errors == 0 {
		t.Fatal("expected a cache error")
	}
}
