package redis

import (
	"github.com/redis/go-redis/v9"

	"github.com/magma-apps/magma-apps-be/internal/infra/env"
)

type Clients struct {
	Cache *redis.Client
	Queue *redis.Client
}

func NewClients(cfg *env.Env) Clients {
	return Clients{
		Cache: redis.NewClient(&redis.Options{Addr: cfg.RedisAddress, Password: cfg.RedisPassword, DB: cfg.RedisDB}),
		Queue: redis.NewClient(&redis.Options{Addr: cfg.RedisAddress, Password: cfg.RedisPassword, DB: cfg.QueueDB}),
	}
}

func (c Clients) Close() {
	_ = c.Queue.Close()
	_ = c.Cache.Close()
}
