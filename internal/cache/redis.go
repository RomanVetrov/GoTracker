package cache

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"gotracker/internal/order"

	"github.com/redis/go-redis/v9"
)

// ErrCacheMiss означает, что запись отсутствует в Redis.
var ErrCacheMiss = errors.New("cache miss")

// RedisCache хранит заказы в Redis с TTL.
type RedisCache struct {
	client *redis.Client
	ttl    time.Duration
}

// NewRedisCache создает Redis-кэш заказов.
func NewRedisCache(addr string, ttl time.Duration) *RedisCache {
	return &RedisCache{
		client: redis.NewClient(&redis.Options{
			Addr: addr,
		}),
		ttl: ttl,
	}
}

// Get читает заказ из Redis по ID.
func (c *RedisCache) Get(ctx context.Context, id int64) (order.Order, error) {
	data, err := c.client.Get(ctx, c.key(id)).Result()
	if err == redis.Nil {
		return order.Order{}, ErrCacheMiss
	}
	if err != nil {
		return order.Order{}, err
	}

	var ord order.Order
	if err := json.Unmarshal([]byte(data), &ord); err != nil {
		return order.Order{}, err
	}

	return ord, nil
}

// Set сохраняет заказ в Redis.
func (c *RedisCache) Set(ctx context.Context, ord order.Order) error {
	data, err := json.Marshal(ord)
	if err != nil {
		return err
	}

	return c.client.Set(ctx, c.key(ord.ID), data, c.ttl).Err()
}

// Delete удаляет заказ из Redis по ID.
func (c *RedisCache) Delete(ctx context.Context, id int64) error {
	return c.client.Del(ctx, c.key(id)).Err()
}

// Ping проверяет доступность Redis.
func (c *RedisCache) Ping(ctx context.Context) error {
	return c.client.Ping(ctx).Err()
}

// Close закрывает клиент Redis.
func (c *RedisCache) Close() error {
	return c.client.Close()
}

// key собирает Redis-ключ для заказа.
func (c *RedisCache) key(id int64) string {
	return fmt.Sprintf("order:%d", id)
}
