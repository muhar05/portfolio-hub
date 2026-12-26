package redis

import (
	"context"
	"encoding/json"
	"errors"
	"time"

	goredis "github.com/redis/go-redis/v9"

	"github.com/muhar05/portfolio-hub/internal/domain"
)

const (
	linkKeyPrefix   = "slug:"
	notFoundMarker  = "__NOT_FOUND__"
	linkCacheTTL    = 24 * time.Hour
	negativeCacheTTL = 60 * time.Second
)

// ErrCacheMiss indicates the key does not exist in Redis yet.
var ErrCacheMiss = errors.New("cache miss")

// LinkCache implements a cache-aside Redis layer for fast slug resolution.
type LinkCache struct {
	client *goredis.Client
}

// NewLinkCache creates a LinkCache backed by go-redis.
func NewLinkCache(client *goredis.Client) *LinkCache {
	return &LinkCache{client: client}
}

// Get returns the cached link, domain.ErrLinkNotFound (for negative cache), or ErrCacheMiss.
func (c *LinkCache) Get(ctx context.Context, slug string) (*domain.CachedLink, error) {
	val, err := c.client.Get(ctx, linkKeyPrefix+slug).Result()
	if errors.Is(err, goredis.Nil) {
		return nil, ErrCacheMiss
	}
	if err != nil {
		return nil, err
	}
	if val == notFoundMarker {
		return nil, domain.ErrLinkNotFound
	}

	var cached domain.CachedLink
	if err := json.Unmarshal([]byte(val), &cached); err != nil {
		return nil, ErrCacheMiss
	}
	return &cached, nil
}

// Set caches a resolved link for 24 hours.
func (c *LinkCache) Set(ctx context.Context, link domain.CachedLink) error {
	payload, err := json.Marshal(link)
	if err != nil {
		return err
	}
	return c.client.Set(ctx, linkKeyPrefix+link.Slug, payload, linkCacheTTL).Err()
}

// SetNotFound stores a short-lived negative cache entry to mitigate cache penetration.
func (c *LinkCache) SetNotFound(ctx context.Context, slug string) error {
	return c.client.Set(ctx, linkKeyPrefix+slug, notFoundMarker, negativeCacheTTL).Err()
}

// Invalidate removes a slug from Redis when it is created, updated, or deleted.
func (c *LinkCache) Invalidate(ctx context.Context, slug string) error {
	return c.client.Del(ctx, linkKeyPrefix+slug).Err()
}
