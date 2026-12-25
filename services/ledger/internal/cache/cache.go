package cache

import (
	"context"
	"expvar"
	"log"
	"os"
	"strconv"
	"sync/atomic"
	"time"

	"github.com/redis/go-redis/v9"
)

var (
	metricHits   = expvar.NewInt("cache_hits")
	metricMisses = expvar.NewInt("cache_misses")
	metricErrors = expvar.NewInt("cache_errors")
)

// Store is a Redis cache. A nil client means the process started without Redis:
// reads miss and writes are ignored.
type Store struct {
	client *redis.Client
	hits   atomic.Uint64
	misses atomic.Uint64
	errors atomic.Uint64
}

type Stats struct {
	Hits   uint64
	Misses uint64
	Errors uint64
}

func Open(ctx context.Context) *Store {
	opts, err := redisOptions()
	if err != nil {
		log.Printf("redis config: %v", err)
		return &Store{}
	}
	return OpenOptions(ctx, opts)
}

func OpenOptions(ctx context.Context, opts *redis.Options) *Store {
	applyLimits(opts)
	client := redis.NewClient(opts)
	pingCtx, cancel := context.WithTimeout(ctx, time.Second)
	defer cancel()
	if err := client.Ping(pingCtx).Err(); err != nil {
		log.Printf("redis unavailable, cache off: %v", err)
		_ = client.Close()
		return &Store{}
	}
	log.Printf("подключение к Redis установлено: %s db=%d", opts.Addr, opts.DB)
	return &Store{client: client}
}

func redisOptions() (*redis.Options, error) {
	if raw := os.Getenv("REDIS_URL"); raw != "" {
		return redis.ParseURL(raw)
	}
	db, err := redisDB()
	if err != nil {
		return nil, err
	}
	return &redis.Options{
		Addr:     envOr("REDIS_ADDR", "localhost:6379"),
		Password: os.Getenv("REDIS_PASSWORD"),
		DB:       db,
	}, nil
}

func applyLimits(opts *redis.Options) {
	opts.DialTimeout = time.Second
	opts.ReadTimeout = 300 * time.Millisecond
	opts.WriteTimeout = 300 * time.Millisecond
	opts.PoolTimeout = 500 * time.Millisecond
	opts.MaxRetries = 1
	opts.MinRetryBackoff = 20 * time.Millisecond
	opts.MaxRetryBackoff = 50 * time.Millisecond
	opts.ContextTimeoutEnabled = true
}

func (s *Store) Stats() Stats {
	if s == nil {
		return Stats{}
	}
	return Stats{Hits: s.hits.Load(), Misses: s.misses.Load(), Errors: s.errors.Load()}
}

func (s *Store) Get(ctx context.Context, key string) (string, bool) {
	if s == nil || s.client == nil {
		s.noteMiss()
		return "", false
	}
	value, err := s.client.Get(ctx, key).Result()
	if err == redis.Nil {
		s.noteMiss()
		return "", false
	}
	if err != nil {
		s.noteError("get", key, err)
		s.noteMiss()
		return "", false
	}
	s.hits.Add(1)
	metricHits.Add(1)
	return value, true
}

func (s *Store) Set(ctx context.Context, key, value string, ttl time.Duration) {
	if s == nil || s.client == nil {
		return
	}
	if err := s.client.Set(ctx, key, value, ttl).Err(); err != nil {
		s.noteError("set", key, err)
	}
}

func (s *Store) Del(ctx context.Context, keys ...string) {
	if s == nil || s.client == nil || len(keys) == 0 {
		return
	}
	if err := s.client.Del(ctx, keys...).Err(); err != nil {
		s.noteError("del", keys[0], err)
	}
}

// Version returns the current cache generation. A missing key is generation 0.
// ok is false when Redis could not be read, and the caller must skip the cache.
func (s *Store) Version(ctx context.Context, key string) (int64, bool) {
	if s == nil || s.client == nil {
		return 0, false
	}
	raw, err := s.client.Get(ctx, key).Result()
	if err == redis.Nil {
		return 0, true
	}
	if err != nil {
		s.noteError("get", key, err)
		return 0, false
	}
	version, err := strconv.ParseInt(raw, 10, 64)
	if err != nil {
		s.noteError("get", key, err)
		return 0, false
	}
	return version, true
}

func (s *Store) Bump(ctx context.Context, keys ...string) {
	if s == nil || s.client == nil {
		return
	}
	for _, key := range keys {
		if err := s.client.Incr(ctx, key).Err(); err != nil {
			s.noteError("incr", key, err)
		}
	}
}

func (s *Store) Close() error {
	if s == nil || s.client == nil {
		return nil
	}
	err := s.client.Close()
	s.client = nil
	return err
}

// DropPrefix is only for tests that reset a private Redis. Writes must not scan
// the keyspace: SCAN walks every key and, on a cluster, every master.
func (s *Store) DropPrefix(ctx context.Context, prefix string) {
	if s == nil || s.client == nil {
		return
	}
	var cursor uint64
	for {
		keys, next, err := s.client.Scan(ctx, cursor, prefix+"*", 100).Result()
		if err != nil {
			s.noteError("scan", prefix, err)
			return
		}
		if len(keys) > 0 {
			s.Del(ctx, keys...)
		}
		cursor = next
		if cursor == 0 {
			return
		}
	}
}

func (s *Store) noteMiss() {
	if s == nil {
		return
	}
	s.misses.Add(1)
	metricMisses.Add(1)
}

func (s *Store) noteError(op, key string, err error) {
	if s == nil {
		return
	}
	s.errors.Add(1)
	metricErrors.Add(1)
	log.Printf("redis %s %s: %v", op, key, err)
}

func redisDB() (int, error) {
	value := os.Getenv("REDIS_DB")
	if value == "" {
		return 0, nil
	}
	db, err := strconv.Atoi(value)
	if err != nil {
		return 0, err
	}
	return db, nil
}

func envOr(key, fallback string) string {
	if value := os.Getenv(key); value != "" {
		return value
	}
	return fallback
}
