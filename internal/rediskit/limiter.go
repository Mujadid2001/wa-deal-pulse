package rediskit

import (
	"context"
	"fmt"
	"time"

	"github.com/Mujadid2001/wa-deal-pulse/internal/convo"
	"github.com/redis/go-redis/v9"
)

var _ convo.Limiter = (*RedisLimiter)(nil)

type RedisLimiter struct {
	Redis  *redis.Client
	Client *redis.Client
}

func NewRedisLimiter(client *redis.Client) *RedisLimiter {
	return &RedisLimiter{Redis: client}
}

func (l *RedisLimiter) Allow(ctx context.Context, key string, limit int, window time.Duration) (bool, error) {
	client := l.redisClient()
	if client == nil {
		return true, nil
	}

	count, err := client.Incr(ctx, key).Result()
	if err != nil {
		return false, fmt.Errorf("increment rate limit: %w", err)
	}
	if count == 1 {
		if err := client.Expire(ctx, key, window).Err(); err != nil {
			return false, fmt.Errorf("expire rate limit key: %w", err)
		}
	}

	return count <= int64(limit), nil
}

func (l *RedisLimiter) redisClient() *redis.Client {
	if l == nil {
		return nil
	}
	if l.Redis != nil {
		return l.Redis
	}
	return l.Client
}
