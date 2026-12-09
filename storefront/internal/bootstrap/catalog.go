package bootstrap

import (
	"context"
	"log/slog"
	"sync"

	"github.com/PouryDev/storefront/internal/adapter/catalogcache"
	"github.com/PouryDev/storefront/internal/adapter/store"
	"github.com/PouryDev/storefront/internal/config"
	"github.com/PouryDev/storefront/internal/usecase/catalog"
)

// StartCatalog starts the rebuildable cache and push-driven outbox consumer.
// Missing or unavailable Redis degrades to indexed PostgreSQL projections.
func StartCatalog(ctx context.Context, c config.Config, repo *store.Store, log *slog.Logger) (*catalog.Service, func()) {
	work, cancel := context.WithCancel(ctx)
	var cache catalog.Cache
	// When Redis is omitted, keep outbox dispatch asleep while still aging
	// PostgreSQL popularity once per day. The singleton event stays durable.
	var ready <-chan struct{} = make(chan struct{})
	var group sync.WaitGroup
	if c.RedisURL != "" {
		redis, err := catalogcache.New(c.RedisURL, c.RedisPrefix, log)
		if err != nil {
			log.Warn("catalog Redis configuration unavailable; using PostgreSQL projections")
		} else {
			cache = redis
			ready = redis.Ready()
			group.Add(1)
			go func() { defer group.Done(); redis.Run(work) }()
		}
	}
	service := catalog.New(repo, cache, log)
	worker := catalog.NewWorker(repo, service, log)
	worker.WaitForCache(ready)
	if cache != nil {
		previous := repo.AfterCommit
		repo.AfterCommit = func() {
			if previous != nil {
				previous()
			}
			worker.Notify()
		}
	}
	group.Add(1)
	go func() { defer group.Done(); worker.Run(work) }()
	return service, func() { cancel(); group.Wait() }
}
