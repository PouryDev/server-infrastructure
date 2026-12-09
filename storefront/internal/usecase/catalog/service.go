// Package catalog serves bounded, public catalog projections. PostgreSQL owns
// the projection; the optional cache only saves repeated rendering reads.
package catalog

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"log/slog"
	"strconv"
	"strings"
	"time"

	"github.com/PouryDev/storefront/internal/domain/shop"
	"github.com/google/uuid"
	"golang.org/x/sync/singleflight"
)

type Source interface {
	CatalogRevision(context.Context) (int64, error)
	CatalogConfig(context.Context) (shop.Settings, int64, error)
	CatalogCollections(context.Context) ([]shop.CollectionSummary, int64, error)
	CatalogCollectionPage(context.Context, string, shop.CatalogQuery) (shop.CollectionPage, error)
	CatalogProductsPage(context.Context, shop.CatalogQuery) (shop.CatalogPage, error)
	CatalogLiveCards(context.Context, []string) (map[string]shop.ProductCard, int64, error)
	CatalogFacets(context.Context) (shop.CatalogFacets, int64, error)
}

// Version includes an incarnation so eviction of the revision key can never
// revive data from an older incarnation, even when a delayed event arrives.
type Version struct {
	Revision int64
	Epoch    string
}

func (v Version) Key() string { return v.Epoch + ":" + strconv.FormatInt(v.Revision, 10) }

// Cache implementations must prefix every key, set TTLs with jitter, and bound
// individual payloads. Advance is an atomic maximum, never an increment.
type Cache interface {
	Version(context.Context) (Version, bool, error)
	Advance(context.Context, int64) (Version, error)
	Get(context.Context, string) ([]byte, bool, error)
	Put(context.Context, string, []byte, time.Duration) error
	Acquire(context.Context, string, string, time.Duration) (bool, error)
	Release(context.Context, string, string) error
}

type Service struct {
	source Source
	cache  Cache
	log    *slog.Logger
	flight singleflight.Group
}

func New(source Source, cache Cache, log *slog.Logger) *Service {
	if log == nil {
		log = slog.Default()
	}
	return &Service{source: source, cache: cache, log: log}
}

func (s *Service) Invalidate(ctx context.Context, revision int64) error {
	if s.cache == nil {
		return nil
	}
	_, err := s.cache.Advance(ctx, revision)
	return err
}

type snapshot[T any] struct {
	Value    T     `json:"value"`
	Revision int64 `json:"revision"`
	Missing  bool  `json:"missing,omitempty"`
}

func (s *Service) Config(ctx context.Context) (shop.Settings, error) {
	v, err := remember(ctx, s, "config", func(ctx context.Context) (snapshot[shop.Settings], error) {
		v, revision, err := s.source.CatalogConfig(ctx)
		return snapshot[shop.Settings]{Value: v.Storefront(), Revision: revision}, err
	})
	return v.Value, err
}

func (s *Service) Facets(ctx context.Context) (shop.CatalogFacets, error) {
	v, err := remember(ctx, s, "facets", func(ctx context.Context) (snapshot[shop.CatalogFacets], error) {
		v, revision, err := s.source.CatalogFacets(ctx)
		return snapshot[shop.CatalogFacets]{Value: v, Revision: revision}, err
	})
	return v.Value, err
}

func (s *Service) Collections(ctx context.Context) ([]shop.CollectionSummary, error) {
	load := func(ctx context.Context) (snapshot[[]shop.CollectionSummary], error) {
		v, revision, err := s.source.CatalogCollections(ctx)
		return snapshot[[]shop.CollectionSummary]{Value: v, Revision: revision}, err
	}
	v, err := remember(ctx, s, "collections", load)
	if err != nil {
		return nil, err
	}
	ids := []string{}
	automatic := false
	for _, c := range v.Value {
		if c.Collection.Mode == "automatic" {
			automatic = true
			for _, p := range c.Preview {
				ids = append(ids, p.ID)
			}
		}
	}
	if automatic {
		_, revision, err := s.source.CatalogLiveCards(ctx, ids)
		if err != nil {
			return nil, err
		}
		if revision != v.Revision {
			v, err = refresh(ctx, s, "collections", load)
			if err != nil {
				return nil, err
			}
		}
	}
	return v.Value, nil
}

func (s *Service) Collection(ctx context.Context, slug string, q shop.CatalogQuery) (shop.CollectionPage, error) {
	var err error
	q, err = normalizeQuery(q)
	if err != nil || slug == "" || len(slug) > 100 {
		return shop.CollectionPage{}, shop.ErrInvalid
	}
	q.Collection = slug
	key := queryKey("collection", q)
	load := func(ctx context.Context) (snapshot[shop.CollectionPage], error) {
		v, err := s.source.CatalogCollectionPage(ctx, slug, q)
		return snapshot[shop.CollectionPage]{Value: v, Revision: v.Revision}, err
	}
	v, err := remember(ctx, s, key, load)
	if err != nil {
		return shop.CollectionPage{}, err
	}
	if v.Value.Collection.Mode == "automatic" || q.Available {
		if changed, err := s.changed(ctx, v.Value.Products, v.Revision); err != nil {
			return shop.CollectionPage{}, err
		} else if changed {
			v, err = refresh(ctx, s, key, load)
			if err != nil {
				return shop.CollectionPage{}, err
			}
		}
	}
	return v.Value, nil
}

func (s *Service) Products(ctx context.Context, q shop.CatalogQuery) (shop.CatalogPage, error) {
	var err error
	q, err = normalizeQuery(q)
	if err != nil {
		return shop.CatalogPage{}, err
	}
	key := queryKey("products", q)
	load := func(ctx context.Context) (snapshot[shop.CatalogPage], error) {
		v, err := s.source.CatalogProductsPage(ctx, q)
		return snapshot[shop.CatalogPage]{Value: v, Revision: v.Revision}, err
	}
	v, err := remember(ctx, s, key, load)
	if err != nil {
		return shop.CatalogPage{}, err
	}
	if q.Available {
		if changed, err := s.changed(ctx, v.Value.Products, v.Revision); err != nil {
			return shop.CatalogPage{}, err
		} else if changed {
			v, err = refresh(ctx, s, key, load)
			if err != nil {
				return shop.CatalogPage{}, err
			}
		}
	}
	return v.Value, nil
}

func (s *Service) changed(ctx context.Context, cards []shop.ProductCard, revision int64) (bool, error) {
	ids := make([]string, 0, len(cards))
	for _, card := range cards {
		ids = append(ids, card.ID)
	}
	_, current, err := s.source.CatalogLiveCards(ctx, ids)
	return current != revision, err
}

func normalizeQuery(q shop.CatalogQuery) (shop.CatalogQuery, error) {
	if q.Limit <= 0 {
		q.Limit = 24
	}
	if q.Limit > 100 || len(q.Cursor) > 1000 || q.Min < 0 || q.Max < 0 || q.Max > 0 && q.Max < q.Min {
		return q, shop.ErrInvalid
	}
	for _, value := range []string{q.Collection, q.Search, q.Category, q.Brand, q.Tag, q.Size, q.Color} {
		if len(value) > 200 {
			return q, shop.ErrInvalid
		}
	}
	q.Search = strings.TrimSpace(q.Search)
	if q.Sort == "" {
		q.Sort = "newest"
	}
	switch q.Sort {
	case "newest", "price-asc", "price-desc", "popular", "discount":
	default:
		return q, shop.ErrInvalid
	}
	return q, nil
}

func queryKey(kind string, q shop.CatalogQuery) string {
	raw, _ := json.Marshal(q)
	sum := sha256.Sum256(raw)
	// Search semantics changed from whole words to prefixes. Do not reuse
	// cached empty results from older application replicas during a rollout.
	if q.Search != "" {
		kind += ":prefix-v1"
	}
	return kind + ":" + hex.EncodeToString(sum[:16])
}

func (s *Service) version(ctx context.Context) (Version, bool) {
	if s.cache == nil {
		return Version{}, false
	}
	v, found, err := s.cache.Version(ctx)
	if err != nil {
		return Version{}, false
	}
	if found {
		return v, true
	}
	raw, err, _ := s.flight.Do("version", func() (any, error) {
		work, cancel := context.WithTimeout(context.WithoutCancel(ctx), 5*time.Second)
		defer cancel()
		// Another waiter/process may already have restored the evicted key.
		if v, ok, err := s.cache.Version(work); err == nil && ok {
			return v, nil
		}
		revision, err := s.source.CatalogRevision(work)
		if err != nil {
			return Version{}, err
		}
		return s.cache.Advance(work, revision)
	})
	if err != nil {
		return Version{}, false
	}
	return raw.(Version), true
}

func read[T any](ctx context.Context, s *Service, key string) (snapshot[T], bool) {
	var out snapshot[T]
	raw, found, err := s.cache.Get(ctx, key)
	if err != nil || !found || json.Unmarshal(raw, &out) != nil {
		return out, false
	}
	return out, true
}

func remember[T any](ctx context.Context, s *Service, key string, load func(context.Context) (snapshot[T], error)) (snapshot[T], error) {
	v, cacheOK := s.version(ctx)
	full := v.Key() + ":" + key
	if cacheOK {
		if out, found := read[T](ctx, s, full); found {
			if out.Missing {
				return out, shop.ErrNotFound
			}
			return out, nil
		}
	}
	return loadShared(ctx, s, key, full, v, cacheOK, false, load)
}

func refresh[T any](ctx context.Context, s *Service, key string, load func(context.Context) (snapshot[T], error)) (snapshot[T], error) {
	v, ok := s.version(ctx)
	return loadShared(ctx, s, key, v.Key()+":"+key, v, ok, true, load)
}

func loadShared[T any](ctx context.Context, s *Service, key, full string, version Version, cacheOK, force bool, load func(context.Context) (snapshot[T], error)) (snapshot[T], error) {
	flightKey := full
	if force {
		flightKey += ":refresh"
	}
	done := s.flight.DoChan(flightKey, func() (any, error) {
		work, cancel := context.WithTimeout(context.WithoutCancel(ctx), 5*time.Second)
		defer cancel()
		if cacheOK && !force {
			if out, found := read[T](work, s, full); found {
				return out, nil
			}
			// One loader across processes on ordinary misses. The wait is
			// bounded; slow/failed Redis must never hold up database fallback.
			token := uuid.NewString()
			locked, err := s.cache.Acquire(work, full, token, 5*time.Second)
			if err == nil && locked {
				defer func() { _ = s.cache.Release(work, full, token) }()
			} else if err == nil {
				for range 5 {
					timer := time.NewTimer(30 * time.Millisecond)
					select {
					case <-work.Done():
						timer.Stop()
						return nil, work.Err()
					case <-timer.C:
					}
					if out, found := read[T](work, s, full); found {
						return out, nil
					}
				}
			}
		}
		out, err := load(work)
		if err != nil && !errors.Is(err, shop.ErrNotFound) {
			return nil, err
		}
		if errors.Is(err, shop.ErrNotFound) {
			out.Missing, out.Revision = true, version.Revision
		}
		if cacheOK {
			if current, err := s.cache.Advance(work, out.Revision); err == nil && current.Revision == out.Revision {
				if raw, err := json.Marshal(out); err == nil {
					ttl := 90 * time.Second
					if out.Missing {
						ttl = 10 * time.Second
					}
					if err := s.cache.Put(work, current.Key()+":"+key, raw, ttl); err != nil {
						s.log.Debug("catalog cache write skipped")
					}
				}
			}
		}
		return out, nil
	})
	select {
	case <-ctx.Done():
		return snapshot[T]{}, ctx.Err()
	case result := <-done:
		if result.Err != nil {
			return snapshot[T]{}, result.Err
		}
		out := result.Val.(snapshot[T])
		// Detach shared slices/maps from another concurrent caller.
		raw, err := json.Marshal(out)
		if err != nil {
			return snapshot[T]{}, err
		}
		var copy snapshot[T]
		if err := json.Unmarshal(raw, &copy); err != nil {
			return copy, err
		}
		if copy.Missing {
			return copy, shop.ErrNotFound
		}
		return copy, nil
	}
}
