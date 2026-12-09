package store

import (
	"context"
	"errors"
	"strconv"
	"strings"
	"time"

	"github.com/redis/go-redis/v9"
)

// TryOnRedis mirrors one encrypted credential (or a removal marker) per
// storefront. This fixed-size mirror does not expire. PostgreSQL owns the
// credential revision, so an unavailable or stale Redis never pins an old key.
type TryOnRedis struct {
	client *redis.Client
	key    string
}

func NewTryOnRedis(redisURL, prefix string) (*TryOnRedis, error) {
	if prefix == "" || !strings.HasSuffix(prefix, ":") {
		return nil, errors.New("Missing storefront Redis prefix")
	}
	opts, err := redis.ParseURL(redisURL)
	if err != nil {
		return nil, err
	}
	opts.ContextTimeoutEnabled = true
	opts.DialTimeout = time.Second
	opts.ReadTimeout = time.Second
	opts.WriteTimeout = time.Second
	opts.MaxRetries = -1
	return &TryOnRedis{client: redis.NewClient(opts), key: prefix + "private:try-on:gapgpt"}, nil
}

func (r *TryOnRedis) Close() error { return r.client.Close() }

func (r *TryOnRedis) read(ctx context.Context, revision int64) (string, bool) {
	ctx, cancel := context.WithTimeout(ctx, 1200*time.Millisecond)
	defer cancel()
	raw, err := r.client.Get(ctx, r.key).Result()
	if err != nil {
		return "", false
	}
	head, value, ok := strings.Cut(raw, "|")
	return value, ok && head == strconv.FormatInt(revision, 10)
}

// A delayed writer or cache refill cannot replace a newer credential. Compare
// decimal strings to preserve the full precision of PostgreSQL bigint.
var tryOnMirror = redis.NewScript(`
local old = redis.call('GET', KEYS[1])
local rev = ARGV[1]
if old then
  local sep = string.find(old, '|', 1, true)
  if sep then
    local prev = string.sub(old, 1, sep - 1)
    if string.match(prev, '^%d+$') and
       (#prev > #rev or (#prev == #rev and prev > rev)) then return 0 end
  end
end
redis.call('SET', KEYS[1], rev .. '|' .. ARGV[2])
return 1
`)

func (r *TryOnRedis) mirror(ctx context.Context, revision int64, encrypted string) error {
	ctx, cancel := context.WithTimeout(ctx, 1500*time.Millisecond)
	defer cancel()
	return tryOnMirror.Run(ctx, r.client, []string{r.key}, strconv.FormatInt(revision, 10), encrypted).Err()
}
