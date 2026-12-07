package store

import (
	"context"
	"errors"
	"fmt"
	"sync"
	"time"

	goredis "github.com/redis/go-redis/v9"
)

// ErrCacheMiss is returned when a key does not exist or has expired.
var ErrCacheMiss = errors.New("cache miss")

// Cache defines the ephemeral key-value operations used by Telegent.
type Cache interface {
	Get(ctx context.Context, key string) (string, error)
	Set(ctx context.Context, key string, value string, ttl time.Duration) error
	Del(ctx context.Context, keys ...string) error
	IncrWithTTL(ctx context.Context, key string, ttl time.Duration) (int64, error)
	Ping(ctx context.Context) error
	Close() error
	Backend() string
}

// OpenCache connects to Redis/Upstash when redisURL is set; otherwise returns an in-memory TTL cache.
func OpenCache(redisURL, token string) (Cache, error) {
	if redisURL == "" {
		return NewMemoryCache(), nil
	}
	return openRedisCache(redisURL, token)
}

type redisCache struct {
	client *goredis.Client
}

func openRedisCache(url, token string) (*redisCache, error) {
	opt, err := goredis.ParseURL(url)
	if err != nil {
		opt = &goredis.Options{
			Addr:     url,
			Password: token,
		}
	} else if token != "" {
		opt.Password = token
	}
	return &redisCache{client: goredis.NewClient(opt)}, nil
}

func (r *redisCache) Get(ctx context.Context, key string) (string, error) {
	v, err := r.client.Get(ctx, key).Result()
	if errors.Is(err, goredis.Nil) {
		return "", ErrCacheMiss
	}
	return v, err
}

func (r *redisCache) Set(ctx context.Context, key string, value string, ttl time.Duration) error {
	return r.client.Set(ctx, key, value, ttl).Err()
}

func (r *redisCache) Del(ctx context.Context, keys ...string) error {
	if len(keys) == 0 {
		return nil
	}
	return r.client.Del(ctx, keys...).Err()
}

func (r *redisCache) IncrWithTTL(ctx context.Context, key string, ttl time.Duration) (int64, error) {
	n, err := r.client.Incr(ctx, key).Result()
	if err != nil {
		return 0, err
	}
	if n == 1 {
		_ = r.client.Expire(ctx, key, ttl).Err()
	}
	return n, nil
}

func (r *redisCache) Ping(ctx context.Context) error {
	if err := r.client.Ping(ctx).Err(); err != nil {
		return fmt.Errorf("cache: redis ping: %w", err)
	}
	return nil
}

func (r *redisCache) Close() error {
	return r.client.Close()
}

func (r *redisCache) Backend() string {
	return "redis"
}

// MemoryCache is a thread-safe in-memory TTL store for local dev, single-node self-hosting, and tests.
type MemoryCache struct {
	mu      sync.RWMutex
	items   map[string]memItem
	counts  map[string]memCounter
	stopCh  chan struct{}
	stopped sync.Once
}

type memItem struct {
	val       string
	expiresAt time.Time
}

type memCounter struct {
	val       int64
	expiresAt time.Time
}

func NewMemoryCache() *MemoryCache {
	m := &MemoryCache{
		items:  make(map[string]memItem),
		counts: make(map[string]memCounter),
		stopCh: make(chan struct{}),
	}
	go m.gcLoop()
	return m
}

func (m *MemoryCache) gcLoop() {
	ticker := time.NewTicker(1 * time.Minute)
	defer ticker.Stop()
	for {
		select {
		case <-ticker.C:
			now := time.Now()
			m.mu.Lock()
			for k, it := range m.items {
				if !it.expiresAt.IsZero() && now.After(it.expiresAt) {
					delete(m.items, k)
				}
			}
			for k, ct := range m.counts {
				if !ct.expiresAt.IsZero() && now.After(ct.expiresAt) {
					delete(m.counts, k)
				}
			}
			m.mu.Unlock()
		case <-m.stopCh:
			return
		}
	}
}

func (m *MemoryCache) Get(_ context.Context, key string) (string, error) {
	m.mu.RLock()
	it, ok := m.items[key]
	m.mu.RUnlock()
	if !ok {
		return "", ErrCacheMiss
	}
	if !it.expiresAt.IsZero() && time.Now().After(it.expiresAt) {
		m.mu.Lock()
		delete(m.items, key)
		m.mu.Unlock()
		return "", ErrCacheMiss
	}
	return it.val, nil
}

func (m *MemoryCache) Set(_ context.Context, key string, value string, ttl time.Duration) error {
	var exp time.Time
	if ttl > 0 {
		exp = time.Now().Add(ttl)
	}
	m.mu.Lock()
	m.items[key] = memItem{val: value, expiresAt: exp}
	m.mu.Unlock()
	return nil
}

func (m *MemoryCache) Del(_ context.Context, keys ...string) error {
	m.mu.Lock()
	for _, k := range keys {
		delete(m.items, k)
		delete(m.counts, k)
	}
	m.mu.Unlock()
	return nil
}

func (m *MemoryCache) IncrWithTTL(_ context.Context, key string, ttl time.Duration) (int64, error) {
	now := time.Now()
	m.mu.Lock()
	defer m.mu.Unlock()
	ct, ok := m.counts[key]
	if !ok || (!ct.expiresAt.IsZero() && now.After(ct.expiresAt)) {
		ct = memCounter{val: 1, expiresAt: now.Add(ttl)}
	} else {
		ct.val++
	}
	m.counts[key] = ct
	return ct.val, nil
}

func (m *MemoryCache) Ping(_ context.Context) error { return nil }

func (m *MemoryCache) Close() error {
	m.stopped.Do(func() { close(m.stopCh) })
	return nil
}

func (m *MemoryCache) Backend() string { return "memory" }
