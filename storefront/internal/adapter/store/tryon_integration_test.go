//go:build integration

package store

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"strings"
	"testing"
	"time"

	kitpg "github.com/PouryDev/server-infrastructure/gokit/postgres"
	"github.com/PouryDev/storefront/internal/domain/shop"
	"github.com/PouryDev/storefront/migrations"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

func TestTryOnCredentialRedisWriteThroughAndRecovery(t *testing.T) {
	if os.Getenv("DATABASE_URL") == "" || os.Getenv("REDIS_URL") == "" || os.Getenv("REDIS_KEY_PREFIX") == "" {
		t.Skip("provide isolated test PostgreSQL and Redis credentials")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	db, err := kitpg.Connect(ctx, kitpg.Config{URL: os.Getenv("DATABASE_URL"), MaxConns: 2, PreparedStatements: true})
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	random := strings.ReplaceAll(uuid.NewString(), "-", "")
	mirror, err := NewTryOnRedis(os.Getenv("REDIS_URL"), os.Getenv("REDIS_KEY_PREFIX")+"tryon-it:"+random+":")
	if err != nil {
		t.Fatal(err)
	}
	defer mirror.Close()
	defer mirror.client.Del(context.WithoutCancel(ctx), mirror.key)
	stop := errors.New("rollback credential fixtures")
	err = db.WithTx(ctx, func(ctx context.Context) error {
		q := db.Querier(ctx)
		schema := pgx.Identifier{"tryon_it_" + random}.Sanitize()
		if _, err := q.Exec(ctx, "CREATE SCHEMA "+schema+"; SET LOCAL search_path TO "+schema, pgx.QueryExecModeSimpleProtocol); err != nil {
			return err
		}
		initial, err := migrations.FS.ReadFile("20261208000001_lenz_tryon.sql")
		if err != nil {
			return err
		}
		creation := "CREATE TABLE shop_tryon_settings" + strings.Split(strings.SplitN(string(initial), "CREATE TABLE shop_tryon_settings", 2)[1], "-- +goose Down")[0]
		if _, err = q.Exec(ctx, creation, pgx.QueryExecModeSimpleProtocol); err != nil {
			return err
		}
		migration, err := migrations.FS.ReadFile("20261208000002_tryon_credential.sql")
		if err != nil {
			return err
		}
		if _, err = q.Exec(ctx, strings.Split(string(migration), "-- +goose Down")[0], pgx.QueryExecModeSimpleProtocol); err != nil {
			return err
		}
		attemptMigration, err := migrations.FS.ReadFile("20261208000003_tryon_attempt_diagnostics.sql")
		if err != nil {
			return err
		}
		if _, err = q.Exec(ctx, strings.Split(string(attemptMigration), "-- +goose Down")[0], pgx.QueryExecModeSimpleProtocol); err != nil {
			return err
		}
		repo := &Store{DB: db, Secret: []byte(strings.Repeat("x", 32)), TryOnCache: mirror}
		cfg := shop.TryOnConfig{Model: shop.DefaultTryOnModel, LivePhoto: true}
		if err := repo.SaveTryOnConfig(ctx, cfg, nil); !errors.Is(err, shop.ErrTryOnKeyRequired) {
			t.Fatalf("enabled without key: %v", err)
		}
		first, second := "fixture-key-initial", "fixture-key-replacement"
		if err := repo.SaveTryOnConfig(ctx, cfg, &first); err != nil {
			return err
		}
		before, err := repo.TryOnConfig(ctx)
		if err != nil || !before.KeyConfigured || before.CredentialRevision != 1 {
			t.Fatalf("initial config: %+v %v", before, err)
		}
		oldCipher, ok := mirror.read(ctx, before.CredentialRevision)
		if !ok || oldCipher == "" || strings.Contains(oldCipher, first) {
			t.Fatal("Redis did not receive only encrypted credential")
		}
		dbCipher, err := repo.tryOnCipher(ctx, before.CredentialRevision)
		if err != nil || dbCipher != oldCipher {
			t.Fatal("Redis mirror differs from PostgreSQL ciphertext")
		}
		if ttl, err := mirror.client.TTL(ctx, mirror.key).Result(); err != nil || ttl != -1 {
			t.Fatalf("credential mirror should not expire: %v %v", ttl, err)
		}
		if got, err := repo.TryOnCredential(ctx, before.CredentialRevision); err != nil || got != first {
			t.Fatal("credential was not read correctly")
		}
		if err := mirror.client.Del(ctx, mirror.key).Err(); err != nil {
			return err
		}
		if got, err := repo.TryOnCredential(ctx, before.CredentialRevision); err != nil || got != first {
			t.Fatal("database fallback failed")
		}
		if _, ok := mirror.read(ctx, before.CredentialRevision); !ok {
			t.Fatal("fallback did not refill Redis")
		}
		if err := repo.SaveTryOnConfig(ctx, cfg, &second); err != nil {
			return err
		}
		if err := mirror.mirror(ctx, before.CredentialRevision, oldCipher); err != nil {
			return err
		}
		after, err := repo.TryOnConfig(ctx)
		if err != nil || after.CredentialRevision != 2 {
			t.Fatal("credential revision not incremented")
		}
		if got, err := repo.TryOnCredential(ctx, after.CredentialRevision); err != nil || got != second {
			t.Fatal("rotation did not replace cached credential")
		}
		if claimed, err := repo.ClaimTryOn(ctx, cfg.Model, before.CredentialRevision); claimed || !errors.Is(err, shop.ErrConflict) {
			t.Fatal("stale credential was able to reserve the paid slot")
		}
		if err := repo.SaveTryOnConfig(ctx, cfg, nil); err != nil {
			return err
		}
		unchanged, err := repo.TryOnConfig(ctx)
		if err != nil || unchanged.CredentialRevision != after.CredentialRevision {
			t.Fatal("metadata save changed the credential")
		}
		if b, _ := json.Marshal(unchanged); strings.Contains(string(b), "KeyConfigured") || strings.Contains(string(b), "CredentialRevision") {
			t.Fatal("private metadata serialized")
		}
		firstClaim, err := repo.ClaimTryOn(ctx, cfg.Model, after.CredentialRevision)
		if err != nil || !firstClaim {
			t.Fatalf("first claim failed: %v", err)
		}
		pending, err := repo.TryOnAttempt(ctx)
		if err != nil || pending == nil || pending.State != "pending" {
			t.Fatal("missing pending attempt")
		}
		if released, err := repo.ReleaseFailedTryOn(ctx, pending.ID); err != nil || released {
			t.Fatal("pending attempt was released")
		}
		diag := shop.TryOnDiagnostics{Status: 404, RequestID: "fixture-404"}
		if err := repo.FinishTryOn(ctx, "failed", diag, shop.TryOnCost{Kind: "unknown"}); err != nil {
			return err
		}
		if claimed, err := repo.ClaimTryOn(ctx, cfg.Model, after.CredentialRevision); err != nil || claimed {
			t.Fatal("failed attempt retried itself")
		}
		failed, err := repo.TryOnAttempt(ctx)
		if err != nil || failed == nil || failed.Status != 404 || failed.RequestID != "fixture-404" || failed.Released {
			t.Fatal("diagnostics not persisted")
		}
		if released, err := repo.ReleaseFailedTryOn(ctx, failed.ID); err != nil || !released {
			t.Fatal("failed attempt could not be released explicitly")
		}
		if released, err := repo.ReleaseFailedTryOn(ctx, failed.ID); err != nil || released {
			t.Fatal("duplicate release accepted")
		}
		if claimed, err := repo.ClaimTryOn(ctx, cfg.Model, after.CredentialRevision); err != nil || !claimed {
			t.Fatal("new explicit slot not usable")
		}
		if err := repo.FinishTryOn(ctx, "completed", shop.TryOnDiagnostics{Status: 200}, shop.TryOnCost{Kind: "unknown"}); err != nil {
			return err
		}
		completed, err := repo.TryOnAttempt(ctx)
		if err != nil || completed == nil || completed.ID == failed.ID || completed.State != "completed" {
			t.Fatal("new attempt did not retain previous ledger row")
		}
		if released, err := repo.ReleaseFailedTryOn(ctx, completed.ID); err != nil || released {
			t.Fatal("completed attempt was released")
		}
		empty := ""
		repo.TryOnCache = nil
		if err := repo.SaveTryOnConfig(ctx, cfg, &empty); !errors.Is(err, shop.ErrTryOnCachePending) {
			t.Fatal("unavailable Redis was not marked as pending")
		}
		removed, err := repo.TryOnConfig(ctx)
		if err != nil || removed.LivePhoto || removed.KeyConfigured {
			t.Fatal("credential removal did not disable real photos")
		}
		repo.TryOnCache = mirror
		if err := repo.SyncTryOnCredential(ctx); err != nil {
			return err
		}
		if marker, ok := mirror.read(ctx, removed.CredentialRevision); !ok || marker != "" {
			t.Fatal("Redis still held a rotated or removed credential")
		}
		if got, err := repo.TryOnCredential(ctx, removed.CredentialRevision); got != "" || !errors.Is(err, shop.ErrTryOnKeyRequired) {
			t.Fatal("removed credential was still available")
		}
		return stop
	})
	if !errors.Is(err, stop) {
		t.Fatal(err)
	}
}
