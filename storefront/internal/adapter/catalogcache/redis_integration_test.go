package catalogcache

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"os"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/PouryDev/storefront/internal/domain/shop"
	"github.com/PouryDev/storefront/internal/usecase/catalog"
	"github.com/google/uuid"
)

func realRedis(t *testing.T, prefix string) *Redis {
	t.Helper()
	if os.Getenv("CATALOG_REDIS_INTEGRATION") != "1" {
		t.Skip("set CATALOG_REDIS_INTEGRATION=1 with shared REDIS_URL/REDIS_KEY_PREFIX")
	}
	if os.Getenv("REDIS_URL") == "" || os.Getenv("REDIS_KEY_PREFIX") == "" {
		t.Fatal("shared Redis configuration is required")
	}
	redis, err := New(os.Getenv("REDIS_URL"), prefix, slog.New(slog.NewTextHandler(io.Discard, nil)))
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(t.Context())
	done := make(chan struct{})
	go func() { defer close(done); redis.Run(ctx) }()
	t.Cleanup(func() { cancel(); <-done })
	end := time.Now().Add(3 * time.Second)
	for time.Now().Before(end) {
		if _, err := redis.Advance(t.Context(), 1); err == nil {
			return redis
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatal("shared Redis did not become reachable")
	return nil
}

func testPrefix() string {
	return strings.TrimSuffix(os.Getenv("REDIS_KEY_PREFIX"), ":") + ":catalog-test:" + uuid.NewString() + ":"
}

func TestSharedRedisPrefixTTLMonotonicRevisionAndEviction(t *testing.T) {
	prefix := testPrefix()
	r := realRedis(t, prefix)
	ctx := t.Context()
	v, err := r.Advance(ctx, 9007199254740993)
	if err != nil {
		t.Fatal(err)
	}
	late, err := r.Advance(ctx, 9007199254740992)
	if err != nil || late.Revision != v.Revision || late.Epoch != v.Epoch {
		t.Fatalf("late event regressed revision: %+v %v", late, err)
	}
	c := r.conn.Load()
	key := c.client.Key("catalog-v1", "generation")
	if !strings.HasPrefix(key, os.Getenv("REDIS_KEY_PREFIX")) {
		t.Fatal("key escaped application ACL prefix")
	}
	ttl, err := c.client.Raw().PTTL(ctx, key).Result()
	if err != nil || ttl < 21*time.Hour || ttl > 24*time.Hour {
		t.Fatalf("generation TTL/jitter missing: %s %v", ttl, err)
	}
	dataKey := v.Key() + ":fixture"
	if err := r.Put(ctx, dataKey, []byte(`{"public":true}`), 2*time.Second); err != nil {
		t.Fatal(err)
	}
	dataTTL, err := c.client.Raw().PTTL(ctx, c.client.Key("catalog-v1", dataKey)).Result()
	if err != nil || dataTTL < 1700*time.Millisecond || dataTTL > 2*time.Second {
		t.Fatalf("data TTL/jitter missing: %s %v", dataTTL, err)
	}
	if err := r.Put(ctx, "oversized", make([]byte, maxDocument+1), time.Second); !errors.Is(err, ErrPayloadSize) {
		t.Fatalf("unbounded payload: %v", err)
	}
	if ok, err := r.Acquire(ctx, "lock-test", "owner", time.Second); err != nil || !ok {
		t.Fatalf("acquire: %v %v", ok, err)
	}
	if err := r.Release(ctx, "lock-test", "other-owner"); err != nil {
		t.Fatal(err)
	}
	if ok, err := r.Acquire(ctx, "lock-test", "competitor", time.Second); err != nil || ok {
		t.Fatalf("foreign token released lock: %v %v", ok, err)
	}
	if err := r.Release(ctx, "lock-test", "owner"); err != nil {
		t.Fatal(err)
	}
	// Exact deletion simulates volatile-lru eviction. A late event must use a
	// fresh incarnation, never reuse an old data key with the same revision.
	if err := c.client.Raw().Del(ctx, key).Err(); err != nil {
		t.Fatal(err)
	}
	newVersion, err := r.Advance(ctx, 1)
	if err != nil || newVersion.Epoch == v.Epoch {
		t.Fatalf("eviction reused stale epoch: %+v %v", newVersion, err)
	}
	if _, found, err := r.Get(ctx, newVersion.Key()+":fixture"); err != nil || found {
		t.Fatalf("eviction revived stale payload: %v %v", found, err)
	}
	// Incompressible data exercises bounded chunks and one batched MGET;
	// every individual Redis value still fits the shared 64 KiB limit.
	random := make([]byte, 3*maxPayload)
	if _, err := rand.Read(random); err != nil {
		t.Fatal(err)
	}
	if err := r.Put(ctx, "chunked", random, time.Second); err != nil {
		t.Fatal(err)
	}
	if got, found, err := r.Get(ctx, "chunked"); err != nil || !found || !bytes.Equal(got, random) {
		t.Fatalf("chunked roundtrip: %v %v", found, err)
	}
	raw, _, err := c.data.Get(ctx, "chunked")
	if err != nil || !bytes.HasPrefix(raw, manifestHeader) {
		t.Fatalf("chunk manifest missing: %v", err)
	}
	var parts manifest
	if err := json.Unmarshal(raw[len(manifestHeader):], &parts); err != nil {
		t.Fatal(err)
	}
	for i := range parts.Parts {
		partKey := c.client.Key("catalog-v1", "chunked", "part", parts.Token, strconv.Itoa(i))
		if ttl, err := c.client.Raw().PTTL(ctx, partKey).Result(); err != nil || ttl <= 0 {
			t.Fatalf("chunk TTL: %s %v", ttl, err)
		}
		if err := c.client.Raw().Del(ctx, partKey).Err(); err != nil {
			t.Fatal(err)
		}
	}
	if _, found, err := r.Get(ctx, "chunked"); err != nil || found {
		t.Fatalf("missing chunks returned partial data: %v %v", found, err)
	}
	if err := c.data.Delete(ctx, "chunked"); err != nil {
		t.Fatal(err)
	}
	// Only known test keys are removed; no SCAN/KEYS/FLUSH is needed.
	if err := c.data.Delete(ctx, dataKey); err != nil {
		t.Fatal(err)
	}
	if err := c.client.Raw().Del(ctx, key).Err(); err != nil {
		t.Fatal(err)
	}
}

type countedSource struct{ loads, collections atomic.Int64 }

func (*countedSource) CatalogRevision(context.Context) (int64, error) { return 1, nil }
func (s *countedSource) CatalogConfig(ctx context.Context) (shop.Settings, int64, error) {
	s.loads.Add(1)
	select {
	case <-ctx.Done():
		return shop.Settings{}, 0, ctx.Err()
	case <-time.After(50 * time.Millisecond):
	}
	return shop.Settings{Name: "cache fixture"}, 1, nil
}
func (s *countedSource) CatalogCollections(context.Context) ([]shop.CollectionSummary, int64, error) {
	s.collections.Add(1)
	collections := make([]shop.CollectionSummary, 100)
	for i := range collections {
		preview := make([]shop.ProductCard, 6)
		for j := range preview {
			preview[j] = shop.ProductCard{ID: strconv.Itoa(i) + "-" + strconv.Itoa(j), Name: strings.Repeat("نام محصول نمونه ", 5), Variants: make([]shop.Variant, 8)}
			for k := range preview[j].Variants {
				preview[j].Variants[k] = shop.Variant{ID: strconv.Itoa(k), Name: "variant", Price: 100000, Stock: 2}
			}
		}
		collections[i] = shop.CollectionSummary{Collection: shop.Collection{ID: strconv.Itoa(i), Mode: "manual"}, Count: 6, Preview: preview}
	}
	return collections, 1, nil
}
func (*countedSource) CatalogCollectionPage(context.Context, string, shop.CatalogQuery) (shop.CollectionPage, error) {
	return shop.CollectionPage{}, shop.ErrNotFound
}
func (*countedSource) CatalogProductsPage(context.Context, shop.CatalogQuery) (shop.CatalogPage, error) {
	return shop.CatalogPage{Revision: 1}, nil
}
func (*countedSource) CatalogLiveCards(context.Context, []string) (map[string]shop.ProductCard, int64, error) {
	return nil, 1, nil
}
func (*countedSource) CatalogFacets(context.Context) (shop.CatalogFacets, int64, error) {
	return shop.CatalogFacets{}, 1, nil
}

type outageCache struct {
	catalog.Cache
	offline atomic.Bool
}

func (c *outageCache) Version(ctx context.Context) (catalog.Version, bool, error) {
	if c.offline.Load() {
		return catalog.Version{}, false, ErrUnavailable
	}
	return c.Cache.Version(ctx)
}

func TestSharedRedisReplicaMissesCoalesceAndOutageRecovers(t *testing.T) {
	prefix := testPrefix()
	first, second := realRedis(t, prefix), realRedis(t, prefix)
	source := &countedSource{}
	log := slog.New(slog.NewTextHandler(io.Discard, nil))
	left, right := catalog.New(source, first, log), catalog.New(source, second, log)
	var group sync.WaitGroup
	for i := range 40 {
		group.Add(1)
		go func() {
			defer group.Done()
			service := left
			if i%2 == 1 {
				service = right
			}
			if v, err := service.Config(t.Context()); err != nil || v.Name != "cache fixture" {
				t.Errorf("read: %s %v", v.Name, err)
			}
		}()
	}
	group.Wait()
	if source.loads.Load() != 1 {
		t.Fatalf("two replicas/40 misses caused %d source loads", source.loads.Load())
	}
	for range 2 {
		if summaries, err := left.Collections(t.Context()); err != nil || len(summaries) != 100 {
			t.Fatalf("large summaries: %d %v", len(summaries), err)
		}
	}
	if source.collections.Load() != 1 {
		t.Fatalf("100 collections bypassed cache: %d source loads", source.collections.Load())
	}
	for range 5 {
		if _, err := right.Config(t.Context()); err != nil {
			t.Fatal(err)
		}
	}
	if source.loads.Load() != 1 {
		t.Fatalf("warm cache made %d source loads", source.loads.Load())
	}
	fault := &outageCache{Cache: first}
	fault.offline.Store(true)
	service := catalog.New(source, fault, log)
	for range 2 {
		if _, err := service.Config(t.Context()); err != nil {
			t.Fatal(err)
		}
	}
	if source.loads.Load() != 3 {
		t.Fatal("outage did not fall back")
	}
	fault.offline.Store(false)
	if _, err := service.Config(t.Context()); err != nil {
		t.Fatal(err)
	}
	if source.loads.Load() != 3 {
		t.Fatal("recovered cache did not resume hits")
	}
	v, _, _ := first.Version(t.Context())
	c := first.conn.Load()
	_ = c.data.Delete(t.Context(), v.Key()+":config", v.Key()+":collections")
	_ = c.client.Raw().Del(t.Context(), c.client.Key("catalog-v1", "generation")).Err()
}
