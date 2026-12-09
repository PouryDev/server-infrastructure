package store

import (
	"context"
	"errors"

	"github.com/PouryDev/storefront/internal/domain/shop"
	"github.com/jackc/pgx/v5"
)

const tryOnCipherScope = "storefront.try-on.gapgpt.v1"

func (s *Store) TryOnConfig(ctx context.Context) (c shop.TryOnConfig, err error) {
	err = s.DB.Querier(ctx).QueryRow(ctx, `SELECT model,live_photo,gapgpt_key_cipher<>'',credential_revision
		FROM shop_tryon_settings WHERE id=true`).Scan(&c.Model, &c.LivePhoto, &c.KeyConfigured, &c.CredentialRevision)
	if errors.Is(err, pgx.ErrNoRows) {
		return shop.TryOnConfig{Model: shop.DefaultTryOnModel}, nil
	}
	return
}

// A nil replacement preserves the existing credential. A pointer to an empty
// value explicitly removes it and disables paid photo try-on in the same commit.
func (s *Store) SaveTryOnConfig(ctx context.Context, c shop.TryOnConfig, replacement *string) error {
	var next string
	var revision int64
	if replacement != nil {
		var err error
		next, err = s.cryptScoped(*replacement, true, tryOnCipherScope)
		if err != nil {
			return err
		}
	}
	err := s.DB.WithTx(ctx, func(tx context.Context) error {
		q := s.DB.Querier(tx)
		if _, err := q.Exec(tx, "INSERT INTO shop_tryon_settings(id,model) VALUES(true,$1) ON CONFLICT(id) DO NOTHING", shop.DefaultTryOnModel); err != nil {
			return err
		}
		var current string
		if err := q.QueryRow(tx, "SELECT gapgpt_key_cipher,credential_revision FROM shop_tryon_settings WHERE id=true FOR UPDATE").Scan(&current, &revision); err != nil {
			return err
		}
		if replacement == nil {
			next = current
		} else {
			revision++
		}
		if replacement != nil && next == "" {
			c.LivePhoto = false
		}
		if c.LivePhoto && next == "" {
			return shop.ErrTryOnKeyRequired
		}
		_, err := q.Exec(tx, `UPDATE shop_tryon_settings SET model=$1,live_photo=$2,gapgpt_key_cipher=$3,
			credential_revision=$4 WHERE id=true`, c.Model, c.LivePhoto, next, revision)
		return err
	})
	if err != nil {
		return err
	}
	if revision > 0 {
		// Commit before write-through. The revision guards the read path even
		// when Redis is down or when another admin saves during this request.
		if s.TryOnCache == nil || s.TryOnCache.mirror(context.WithoutCancel(ctx), revision, next) != nil {
			return shop.ErrTryOnCachePending
		}
	}
	return nil
}

func (s *Store) tryOnCipher(ctx context.Context, revision int64) (string, error) {
	var encrypted string
	err := s.DB.Querier(ctx).QueryRow(ctx, `SELECT gapgpt_key_cipher FROM shop_tryon_settings
		WHERE id=true AND credential_revision=$1`, revision).Scan(&encrypted)
	return encrypted, missing(err)
}

func (s *Store) TryOnCredential(ctx context.Context, revision int64) (string, error) {
	if revision <= 0 {
		return "", shop.ErrTryOnKeyRequired
	}
	if s.TryOnCache != nil {
		if cipher, ok := s.TryOnCache.read(ctx, revision); ok && cipher != "" {
			if clear, err := s.cryptScoped(cipher, false, tryOnCipherScope); err == nil {
				return clear, nil
			}
		}
	}
	cipher, err := s.tryOnCipher(ctx, revision)
	if errors.Is(err, shop.ErrNotFound) {
		return "", shop.ErrConflict
	}
	if err != nil {
		return "", err
	}
	if cipher == "" {
		return "", shop.ErrTryOnKeyRequired
	}
	clear, err := s.cryptScoped(cipher, false, tryOnCipherScope)
	if err != nil {
		return "", err
	}
	if s.TryOnCache != nil {
		_ = s.TryOnCache.mirror(ctx, revision, cipher)
	}
	return clear, nil
}

// Reconcile even without traffic after Redis restarts or misses an admin write.
func (s *Store) SyncTryOnCredential(ctx context.Context) error {
	if s.TryOnCache == nil {
		return nil
	}
	c, err := s.TryOnConfig(ctx)
	if err != nil || c.CredentialRevision == 0 {
		return err
	}
	if _, present := s.TryOnCache.read(ctx, c.CredentialRevision); present {
		return nil
	}
	cipher, err := s.tryOnCipher(ctx, c.CredentialRevision)
	if errors.Is(err, shop.ErrNotFound) {
		return nil
	} // A concurrent save owns the new revision.
	if err != nil {
		return err
	}
	return s.TryOnCache.mirror(ctx, c.CredentialRevision, cipher)
}

func (s *Store) TryOnAttempt(ctx context.Context) (*shop.TryOnAttempt, error) {
	v := &shop.TryOnAttempt{}
	e := s.DB.Querier(ctx).QueryRow(ctx, `SELECT attempt_no,model,cost_usd,cost_kind,state,created_at,released,provider_request_id,provider_status,provider_code
		FROM (
		    SELECT attempt_no,model,cost_usd,cost_kind,state,created_at,false AS released,provider_request_id,provider_status,provider_code FROM shop_tryon_paid_attempt
		    UNION ALL
		    SELECT attempt_no,model,cost_usd,cost_kind,state,created_at,true AS released,provider_request_id,provider_status,provider_code FROM shop_tryon_paid_attempt_history
		) previous ORDER BY attempt_no DESC LIMIT 1`).
		Scan(&v.ID, &v.Model, &v.USD, &v.Kind, &v.State, &v.CreatedAt, &v.Released, &v.RequestID, &v.Status, &v.Code)
	if errors.Is(e, pgx.ErrNoRows) {
		return nil, nil
	}
	return v, e
}
func (s *Store) ClaimTryOn(ctx context.Context, model string, revision int64) (bool, error) {
	var eligible, claimed bool
	err := s.DB.Querier(ctx).QueryRow(ctx, `WITH eligible AS (
	    SELECT id FROM shop_tryon_settings WHERE id=true AND model=$1 AND live_photo
	      AND credential_revision=$2 FOR SHARE
	), inserted AS (
	    INSERT INTO shop_tryon_paid_attempt(id,model) SELECT id,$1 FROM eligible
	    ON CONFLICT DO NOTHING RETURNING id
	) SELECT EXISTS(SELECT 1 FROM eligible), EXISTS(SELECT 1 FROM inserted)`, model, revision).Scan(&eligible, &claimed)
	if err == nil && !eligible {
		return false, shop.ErrConflict
	}
	return claimed, err
}

func (s *Store) FinishTryOn(ctx context.Context, state string, d shop.TryOnDiagnostics, c shop.TryOnCost) error {
	_, e := s.DB.Querier(ctx).Exec(ctx, `UPDATE shop_tryon_paid_attempt SET state=$1,provider_request_id=$2,
		cost_usd=$3,cost_kind=$4,provider_status=$5,provider_code=$6 WHERE id=true AND state='pending'`,
		state, d.RequestID, c.USD, c.Kind, d.Status, d.Code)
	return e
}

// Releasing requires the exact failed row displayed to the admin. Neither a
// repeated confirmation nor a successful/in-flight attempt can create a slot.
func (s *Store) ReleaseFailedTryOn(ctx context.Context, id int64) (bool, error) {
	tag, e := s.DB.Querier(ctx).Exec(ctx, `WITH moved AS (
		DELETE FROM shop_tryon_paid_attempt WHERE attempt_no=$1 AND state='failed'
		    RETURNING id,model,cost_usd,cost_kind,state,provider_request_id,created_at,attempt_no,provider_status,provider_code
	)
	INSERT INTO shop_tryon_paid_attempt_history (id,model,cost_usd,cost_kind,state,provider_request_id,created_at,attempt_no,provider_status,provider_code)
	    SELECT id,model,cost_usd,cost_kind,state,provider_request_id,created_at,attempt_no,provider_status,provider_code FROM moved`, id)
	return tag.RowsAffected() == 1, e
}
