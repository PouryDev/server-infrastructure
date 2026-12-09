package store

import (
	"context"
	"encoding/json"
	"errors"
	"time"

	"github.com/PouryDev/storefront/internal/domain/shop"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

func (s *Store) encryptNotificationToken(ctx context.Context, token string) (string, error) {
	if token == "" {
		return "", nil
	}
	var stored string
	err := s.DB.Querier(ctx).QueryRow(ctx, `SELECT COALESCE(data#>>'{orderNotifications,botToken}','') FROM shop_settings WHERE id=true`).Scan(&stored)
	if err != nil && !errors.Is(err, pgx.ErrNoRows) {
		return "", err
	}
	if stored != "" {
		plain, err := s.crypt(stored, false)
		if err != nil {
			return "", err
		}
		if plain == token {
			// Retain the ciphertext for unchanged credentials. Otherwise an
			// unrelated settings save would look like a credential correction.
			return stored, nil
		}
	}
	return s.crypt(token, true)
}

// EnqueuePaidOrderNotification is called inside the successful verification
// transaction, after saving the paid order and its gateway verification audit.
// A historical/duplicate callback never calls it; legacy unsent registration
// rows can be promoted, while sent and verified events remain deduplicated.
func (s *Store) EnqueuePaidOrderNotification(ctx context.Context, order shop.Order) error {
	if !shop.PaidOrderNotificationEligible(order) {
		return nil
	}
	result, err := s.DB.Querier(ctx).Exec(ctx, `INSERT INTO shop_order_notifications(id,configuration,verified)
 SELECT o.id,s.data->'orderNotifications',true FROM shop_orders o CROSS JOIN shop_settings s
 WHERE o.id=$1 AND s.id=true AND o.payment_status='paid' AND o.gateway NOT IN ('','free') AND o.total>0
  AND o.authority<>'' AND btrim(COALESCE(o.data->>'reference',''))<>''
  AND EXISTS(SELECT 1 FROM shop_audit a WHERE a.subject=o.id AND a.actor='gateway' AND a.action='payment.verified')
  AND s.data#>>'{orderNotifications,enabled}'='true'
  AND s.data#>>'{orderNotifications,provider}' IN ('telegram','bale')
  AND COALESCE(s.data#>>'{orderNotifications,botToken}','')<>''
  AND COALESCE(s.data#>>'{orderNotifications,groupId}','')<>''
 ON CONFLICT(id) DO UPDATE SET configuration=excluded.configuration,verified=true,state='pending',
  attempts=0,available_at=clock_timestamp(),lease='',leased_until='-infinity',last_error_code='',sent_at=NULL
 WHERE NOT shop_order_notifications.verified AND shop_order_notifications.state<>'sent'`, order.ID)
	if err == nil && result.RowsAffected() > 0 {
		s.orderNotificationWrite(ctx)
	}
	return err
}

func (s *Store) ClaimOrderNotification(ctx context.Context) (shop.OrderNotificationEvent, error) {
	var event shop.OrderNotificationEvent
	var captured []byte
	err := s.DB.Querier(ctx).QueryRow(ctx, `UPDATE shop_order_notifications SET
 lease=$1,leased_until=clock_timestamp()+interval '2 minutes',attempts=attempts+1
 WHERE id=(SELECT id FROM shop_order_notifications WHERE state='pending' AND verified
  AND available_at<=clock_timestamp() AND leased_until<=clock_timestamp()
  ORDER BY available_at,id FOR UPDATE SKIP LOCKED LIMIT 1)
 RETURNING id,configuration,lease,attempts`, uuid.NewString()).Scan(&event.ID, &captured, &event.Lease, &event.Attempts)
	if err != nil {
		return event, missing(err)
	}
	var snapshot shop.OrderNotificationSettings
	if err = json.Unmarshal(captured, &snapshot); err != nil {
		return event, err
	}
	current, err := s.Settings(ctx, false)
	if err != nil {
		return event, err
	}
	// A credential correction for the same target applies to retries. Disabling
	// the integration or selecting another target must not reroute old orders.
	event.Order, err = s.Order(ctx, event.ID, false)
	if err != nil {
		return event, err
	}
	if !shop.PaidOrderNotificationEligible(event.Order) {
		return event, nil
	}
	var verified bool
	if err := s.DB.Querier(ctx).QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM shop_audit WHERE subject=$1 AND actor='gateway' AND action='payment.verified')`, event.ID).Scan(&verified); err != nil {
		return event, err
	}
	config := current.OrderNotifications
	if verified && config.Enabled && config.Provider == snapshot.Provider && config.GroupID == snapshot.GroupID {
		event.Config = config
	}
	return event, nil
}

func (s *Store) CompleteOrderNotification(ctx context.Context, event shop.OrderNotificationEvent) error {
	state := "suppressed"
	if event.Config.Enabled {
		state = "sent"
	}
	_, err := s.DB.Querier(ctx).Exec(ctx, `UPDATE shop_order_notifications SET state=$3,
 sent_at=CASE WHEN $3='sent' THEN clock_timestamp() ELSE NULL END,
 configuration='{}'::jsonb,lease='',leased_until='-infinity',last_error_code=''
 WHERE id=$1 AND lease=$2 AND state='pending'`, event.ID, event.Lease, state)
	return err
}

// RetryOrderNotification parks permanent failures when delay is negative until
// the administrator changes the integration. Other failures use bounded backoff.
func (s *Store) RetryOrderNotification(ctx context.Context, event shop.OrderNotificationEvent, delay time.Duration, code string) error {
	state := "pending"
	if delay < 0 {
		state = "failed"
	}
	seconds := min(max(delay.Seconds(), 0), 86400)
	_, err := s.DB.Querier(ctx).Exec(ctx, `UPDATE shop_order_notifications SET state=$3,
 available_at=clock_timestamp()+$4*interval '1 second',lease='',leased_until='-infinity',last_error_code=$5
 WHERE id=$1 AND lease=$2 AND state='pending'`, event.ID, event.Lease, state, seconds, shop.NotificationErrorCode(code))
	return err
}

func (s *Store) OrderNotificationStatus(ctx context.Context) (shop.OrderNotificationStatus, error) {
	var status shop.OrderNotificationStatus
	err := s.DB.Querier(ctx).QueryRow(ctx, `SELECT
 count(*) FILTER(WHERE state='pending'),count(*) FILTER(WHERE state='failed'),count(*) FILTER(WHERE state='sent'),
 max(sent_at),COALESCE((SELECT last_error_code FROM shop_order_notifications
  WHERE state IN ('pending','failed') AND last_error_code<>'' ORDER BY available_at DESC,id DESC LIMIT 1),'')
 FROM shop_order_notifications`).Scan(&status.Pending, &status.Failed, &status.Sent, &status.LastSentAt, &status.LastErrorCode)
	if status.LastErrorCode != "" {
		status.LastErrorCode = shop.NotificationErrorCode(status.LastErrorCode)
	}
	return status, err
}
