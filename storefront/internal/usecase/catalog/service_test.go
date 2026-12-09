package catalog

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/PouryDev/storefront/internal/domain/shop"
)

type sourceStub struct {
	revision atomic.Int64
	configs  atomic.Int64
	pages    atomic.Int64
	live     atomic.Int64
	delay    time.Duration
	missing  bool
}

func (f *sourceStub) CatalogRevision(context.Context) (int64, error) { return f.revision.Load(), nil }
func (f *sourceStub) CatalogConfig(ctx context.Context) (shop.Settings, int64, error) {
	f.configs.Add(1)
	if f.delay > 0 {
		select {
		case <-ctx.Done():
			return shop.Settings{}, 0, ctx.Err()
		case <-time.After(f.delay):
		}
	}
	return shop.Settings{Name: "public", GapchiIdentitySecret: "private", Torob: shop.TorobSettings{WebhookToken: "private"}}, f.revision.Load(), nil
}
func (f *sourceStub) CatalogCollections(context.Context) ([]shop.CollectionSummary, int64, error) {
	return []shop.CollectionSummary{}, f.revision.Load(), nil
}
func (f *sourceStub) CatalogCollectionPage(context.Context, string, shop.CatalogQuery) (shop.CollectionPage, error) {
	f.pages.Add(1)
	if f.missing {
		return shop.CollectionPage{}, shop.ErrNotFound
	}
	revision := f.revision.Load()
	products := []shop.ProductCard{{ID: "in-stock", Active: true, Variants: []shop.Variant{{Stock: 1}}}}
	if revision > 1 {
		products = []shop.ProductCard{{ID: "replacement", Active: true, Variants: []shop.Variant{{Stock: 1}}}}
	}
	return shop.CollectionPage{Collection: shop.Collection{Mode: "automatic"}, Products: products, Total: int(revision), Revision: revision}, nil
}
func (f *sourceStub) CatalogProductsPage(context.Context, shop.CatalogQuery) (shop.CatalogPage, error) {
	f.pages.Add(1)
	return shop.CatalogPage{Products: []shop.ProductCard{{ID: "one"}}, Revision: f.revision.Load()}, nil
}
func (f *sourceStub) CatalogLiveCards(context.Context, []string) (map[string]shop.ProductCard, int64, error) {
	f.live.Add(1)
	return map[string]shop.ProductCard{}, f.revision.Load(), nil
}
func (f *sourceStub) CatalogFacets(context.Context) (shop.CatalogFacets, int64, error) {
	return shop.CatalogFacets{}, f.revision.Load(), nil
}

type cacheStub struct {
	mu      sync.Mutex
	version Version
	values  map[string][]byte
	locks   map[string]string
	err     error
}

func newCacheStub() *cacheStub {
	return &cacheStub{values: map[string][]byte{}, locks: map[string]string{}}
}
func (c *cacheStub) Version(context.Context) (Version, bool, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.version, c.version.Epoch != "", c.err
}
func (c *cacheStub) Advance(_ context.Context, revision int64) (Version, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.err != nil {
		return Version{}, c.err
	}
	if c.version.Epoch == "" {
		c.version.Epoch = "test"
	}
	c.version.Revision = max(c.version.Revision, revision)
	return c.version, nil
}
func (c *cacheStub) Get(_ context.Context, key string) ([]byte, bool, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	raw, ok := c.values[key]
	return append([]byte(nil), raw...), ok, c.err
}
func (c *cacheStub) Put(_ context.Context, key string, value []byte, _ time.Duration) error {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.err == nil {
		c.values[key] = append([]byte(nil), value...)
	}
	return c.err
}
func (c *cacheStub) Acquire(_ context.Context, key, token string, _ time.Duration) (bool, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.err != nil {
		return false, c.err
	}
	if c.locks[key] != "" {
		return false, nil
	}
	c.locks[key] = token
	return true, nil
}
func (c *cacheStub) Release(_ context.Context, key, token string) error {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.locks[key] == token {
		delete(c.locks, key)
	}
	return nil
}
func quietLog() *slog.Logger { return slog.New(slog.NewTextHandler(io.Discard, nil)) }

func TestPrefixSearchDoesNotReuseWholeWordCache(t *testing.T) {
	for _, collection := range []string{"", "picks"} {
		source, cache := &sourceStub{}, newCacheStub()
		source.revision.Store(1)
		cache.version = Version{Epoch: "test", Revision: 1}
		q, err := normalizeQuery(shop.CatalogQuery{Search: "دستب", Collection: collection})
		if err != nil {
			t.Fatal(err)
		}
		kind := "products"
		if collection != "" {
			kind = "collection"
		}
		raw, _ := json.Marshal(q)
		sum := sha256.Sum256(raw)
		legacyKey := cache.version.Key() + ":" + kind + ":" + hex.EncodeToString(sum[:16])
		cache.values[legacyKey] = []byte(`{"value":{"products":[],"total":0},"revision":1}`)
		service := New(source, cache, quietLog())
		for range 2 {
			if collection == "" {
				page, err := service.Products(t.Context(), q)
				if err != nil || len(page.Products) != 1 {
					t.Fatalf("cached whole-word miss reused: %+v %v", page, err)
				}
			} else {
				page, err := service.Collection(t.Context(), collection, q)
				if err != nil || len(page.Products) != 1 {
					t.Fatalf("cached collection miss reused: %+v %v", page, err)
				}
			}
		}
		if source.pages.Load() != 1 {
			t.Fatal("prefix results were not cached")
		}
	}
}

func TestWarmConfigAndCatalogAvoidRepeatedSourceReads(t *testing.T) {
	source, cache := &sourceStub{}, newCacheStub()
	source.revision.Store(1)
	service := New(source, cache, quietLog())
	for range 3 {
		config, err := service.Config(t.Context())
		if err != nil || config.Name != "public" || config.GapchiIdentitySecret != "" || config.Torob.WebhookToken != "" {
			t.Fatalf("public config leaked or failed: %+v %v", config, err)
		}
		if _, err := service.Products(t.Context(), shop.CatalogQuery{Limit: 24}); err != nil {
			t.Fatal(err)
		}
	}
	if source.configs.Load() != 1 || source.pages.Load() != 1 || source.live.Load() != 0 {
		t.Fatalf("warm reads reached source: config=%d pages=%d live=%d", source.configs.Load(), source.pages.Load(), source.live.Load())
	}
}

func TestAutomaticPageReloadsCountAndRefillsWhenLiveRevisionChanges(t *testing.T) {
	source := &sourceStub{}
	source.revision.Store(1)
	service := New(source, newCacheStub(), quietLog())
	first, err := service.Collection(t.Context(), "summer", shop.CatalogQuery{})
	if err != nil || first.Total != 1 {
		t.Fatalf("initial: %+v %v", first, err)
	}
	if _, err = service.Collection(t.Context(), "summer", shop.CatalogQuery{}); err != nil {
		t.Fatal(err)
	}
	if source.pages.Load() != 1 {
		t.Fatal("warm automatic page rebuilt unnecessarily")
	}
	// Simulate a commit before its outbox wake is processed. The cheap live
	// revision check still detects newly available members, not just removals.
	source.revision.Store(2)
	second, err := service.Collection(t.Context(), "summer", shop.CatalogQuery{})
	if err != nil || second.Total != 2 || len(second.Products) != 1 || second.Products[0].ID != "replacement" {
		t.Fatalf("stale/refill: %+v %v", second, err)
	}
	if source.pages.Load() != 2 || source.live.Load() != 3 {
		t.Fatalf("expected one batched guard per read, conditional rebuild: pages=%d live=%d", source.pages.Load(), source.live.Load())
	}
}

func TestConcurrentMissesCoalesceAndCallerCancellationDoesNotCancelLoader(t *testing.T) {
	source := &sourceStub{delay: 50 * time.Millisecond}
	source.revision.Store(1)
	service := New(source, newCacheStub(), quietLog())
	var group sync.WaitGroup
	for range 30 {
		group.Add(1)
		go func() {
			defer group.Done()
			if _, err := service.Config(t.Context()); err != nil {
				t.Error(err)
			}
		}()
	}
	group.Wait()
	if source.configs.Load() != 1 {
		t.Fatalf("stampede: %d source queries", source.configs.Load())
	}
	// Each caller receives independent maps/slices even when a load was shared.
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if _, err := New(source, nil, quietLog()).Config(ctx); !errors.Is(err, context.Canceled) {
		t.Fatalf("cancellation: %v", err)
	}
}

func TestRedisOutageFallsBackAndRecoversWithoutRestart(t *testing.T) {
	source, cache := &sourceStub{}, newCacheStub()
	source.revision.Store(1)
	cache.err = errors.New("offline")
	service := New(source, cache, quietLog())
	for range 2 {
		if _, err := service.Config(t.Context()); err != nil {
			t.Fatal(err)
		}
	}
	if source.configs.Load() != 2 {
		t.Fatal("outage must use source")
	}
	cache.mu.Lock()
	cache.err = nil
	cache.mu.Unlock()
	for range 2 {
		if _, err := service.Config(t.Context()); err != nil {
			t.Fatal(err)
		}
	}
	if source.configs.Load() != 3 {
		t.Fatalf("recovered cache did not hit: %d", source.configs.Load())
	}
}

func TestMissingCollectionHasShortNegativeCache(t *testing.T) {
	source := &sourceStub{missing: true}
	source.revision.Store(1)
	service := New(source, newCacheStub(), quietLog())
	for range 2 {
		if _, err := service.Collection(t.Context(), "missing", shop.CatalogQuery{}); !errors.Is(err, shop.ErrNotFound) {
			t.Fatal(err)
		}
	}
	if source.pages.Load() != 1 {
		t.Fatalf("negative cache missed: %d", source.pages.Load())
	}
}
