package service

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/redis/go-redis/v9"
)

func TestNoopCache_Get(t *testing.T) {
	c := NewNoopCache()
	v, err := c.Get(context.Background(), "any")
	if v != "" {
		t.Errorf("noopCache.Get should return empty string, got: %s", v)
	}
	if !errors.Is(err, redis.Nil) {
		t.Errorf("noopCache.Get should return redis.Nil, got: %v", err)
	}
}

func TestNoopCache_Set(t *testing.T) {
	c := NewNoopCache()
	if err := c.Set(context.Background(), "k", "v", time.Second); err != nil {
		t.Errorf("noopCache.Set should always return nil, got: %v", err)
	}
}

func TestNoopCache_Del(t *testing.T) {
	c := NewNoopCache()
	if err := c.Del(context.Background(), "k"); err != nil {
		t.Errorf("noopCache.Del should always return nil, got: %v", err)
	}
}
