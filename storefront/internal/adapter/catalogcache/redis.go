// Package catalogcache implements an expendable Redis cache for public catalog
// projections. Keys are scoped with the shared infrastructure's redisx client.
package catalogcache

import (
	"bytes"
	"compress/gzip"
	"context"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"math/rand/v2"
	"net/url"
	"strconv"
	"strings"
	"sync/atomic"
	"time"

	"github.com/PouryDev/server-infrastructure/gokit/redisx"
	"github.com/PouryDev/storefront/internal/usecase/catalog"
	"github.com/google/uuid"
	"github.com/redis/go-redis/v9"
)

const maxPayload = 64 << 10
const maxDocument = 4 << 20

var plainHeader = []byte("\x00storefront:plain:")
var gzipHeader = []byte("\x00storefront:gzip:")
var manifestHeader = []byte("\x00storefront:parts:")

type manifest struct {
	Token string `json:"token"`
	Parts int    `json:"parts"`
	Size  int    `json:"size"`
}

var (
	ErrUnavailable = errors.New("catalog cache unavailable")
	ErrPayloadSize = errors.New("catalog cache document exceeds 4 MiB")
)

type connection struct {
	client *redisx.Client
	data   *redisx.Cache
}

type Redis struct {
	url    string
	prefix string
	log    *slog.Logger
	conn   atomic.Pointer[connection]
	warned atomic.Int64
	ready  chan struct{}
}

// New validates configuration without making Redis a startup dependency. Run
// establishes the connection in the background and redisx/go-redis reconnects
// after subsequent disconnects. Credentials are never included in errors/logs.
func New(rawURL, prefix string, log *slog.Logger) (*Redis, error) {
	if prefix == "" {
		return nil, errors.New("REDIS_KEY_PREFIX is required when REDIS_URL is configured")
	}
	u, err := url.Parse(rawURL)
	if err != nil {
		return nil, errors.New("invalid REDIS_URL")
	}
	q := u.Query()
	for key, value := range map[string]string{"dial_timeout": "100ms", "read_timeout": "100ms", "write_timeout": "100ms", "pool_timeout": "100ms", "max_retries": "-1", "pool_size": "8", "min_idle_conns": "0"} {
		q.Set(key, value)
	}
	u.RawQuery = q.Encode()
	if _, err := redis.ParseURL(u.String()); err != nil {
		return nil, errors.New("invalid REDIS_URL")
	}
	if log == nil {
		log = slog.Default()
	}
	return &Redis{url: u.String(), prefix: prefix, log: log, ready: make(chan struct{})}, nil
}

// Ready closes after the first successful connection. Waiting for it prevents
// startup recovery from unnecessarily deferring a healthy Redis by a minute.
func (r *Redis) Ready() <-chan struct{} { return r.ready }

func (r *Redis) Run(ctx context.Context) {
	for {
		client, err := redisx.Connect(ctx, redisx.Config{URL: r.url, KeyPrefix: r.prefix, StartupTimeout: time.Second, Logger: r.log})
		if err == nil {
			r.conn.Store(&connection{client: client, data: client.NewCache("catalog-v1")})
			close(r.ready)
			<-ctx.Done()
			_ = client.Close()
			return
		}
		r.warning()
		timer := time.NewTimer(5*time.Second + time.Duration(rand.Int64N(int64(time.Second))))
		select {
		case <-ctx.Done():
			timer.Stop()
			return
		case <-timer.C:
		}
	}
}

func (r *Redis) warning() {
	now := time.Now().Unix()
	before := r.warned.Load()
	if now-before >= 30 && r.warned.CompareAndSwap(before, now) {
		r.log.Warn("catalog cache unavailable; serving PostgreSQL projections")
	}
}

func (r *Redis) current() (*connection, error) {
	if c := r.conn.Load(); c != nil {
		return c, nil
	}
	r.warning()
	return nil, ErrUnavailable
}

func parseVersion(value string) (catalog.Version, error) {
	epoch, revision, ok := strings.Cut(value, "|")
	n, err := strconv.ParseInt(revision, 10, 64)
	if !ok || epoch == "" || n < 0 || err != nil {
		return catalog.Version{}, errors.New("invalid catalog cache version")
	}
	return catalog.Version{Epoch: epoch, Revision: n}, nil
}

func (r *Redis) Version(ctx context.Context) (catalog.Version, bool, error) {
	c, err := r.current()
	if err != nil {
		return catalog.Version{}, false, err
	}
	value, err := c.client.Raw().Get(ctx, c.client.Key("catalog-v1", "generation")).Result()
	if errors.Is(err, redis.Nil) {
		return catalog.Version{}, false, nil
	}
	if err != nil {
		r.warning()
		return catalog.Version{}, false, ErrUnavailable
	}
	v, err := parseVersion(value)
	return v, err == nil, err
}

// String comparison keeps all nonnegative int64 revisions ordered exactly;
// Lua numbers would lose precision above 2^53. A new epoch on a missing key
// prevents an evicted generation from resurrecting an older cached page.
const advanceScript = `
local raw = redis.call('GET', KEYS[1])
local epoch = ARGV[2]
local incoming = ARGV[1]
local current = nil
if raw then
  local sep = string.find(raw, '|', 1, true)
  if sep then epoch = string.sub(raw, 1, sep-1); current = string.sub(raw, sep+1) end
end
if not current or #incoming > #current or (#incoming == #current and incoming > current) then current = incoming end
local value = epoch .. '|' .. current
redis.call('SET', KEYS[1], value, 'PX', ARGV[3])
return value`

func (r *Redis) Advance(ctx context.Context, revision int64) (catalog.Version, error) {
	if revision < 0 {
		return catalog.Version{}, errors.New("invalid catalog revision")
	}
	c, err := r.current()
	if err != nil {
		return catalog.Version{}, err
	}
	value, err := c.client.Raw().Eval(ctx, advanceScript, []string{c.client.Key("catalog-v1", "generation")}, strconv.FormatInt(revision, 10), uuid.NewString(), jitter(24*time.Hour).Milliseconds()).Text()
	if err != nil {
		r.warning()
		return catalog.Version{}, ErrUnavailable
	}
	return parseVersion(value)
}

func (r *Redis) Get(ctx context.Context, key string) ([]byte, bool, error) {
	c, err := r.current()
	if err != nil {
		return nil, false, err
	}
	value, found, err := c.data.Get(ctx, key)
	if err != nil {
		r.warning()
		return nil, false, ErrUnavailable
	}
	if len(value) > maxPayload {
		return nil, false, ErrPayloadSize
	}
	if !found {
		return nil, false, nil
	}
	if bytes.HasPrefix(value, manifestHeader) {
		var m manifest
		if json.Unmarshal(value[len(manifestHeader):], &m) != nil || m.Token == "" || m.Parts < 2 || m.Parts > 65 || m.Size > maxDocument+len(plainHeader) || m.Size <= maxPayload {
			return nil, false, ErrPayloadSize
		}
		keys := make([]string, m.Parts)
		for i := range keys {
			keys[i] = c.client.Key("catalog-v1", key, "part", m.Token, strconv.Itoa(i))
		}
		parts, err := c.client.Raw().MGet(ctx, keys...).Result()
		if err != nil {
			r.warning()
			return nil, false, ErrUnavailable
		}
		value = make([]byte, 0, m.Size)
		for _, part := range parts {
			data, ok := part.(string)
			if !ok || len(data) > maxPayload || len(value)+len(data) > m.Size {
				return nil, false, nil // Evicted/expired chunk: rebuild the whole view.
			}
			value = append(value, data...)
		}
		if len(value) != m.Size {
			return nil, false, nil
		}
	}
	decoded, err := decode(value)
	return decoded, err == nil, err
}

func (r *Redis) Put(ctx context.Context, key string, value []byte, ttl time.Duration) error {
	if len(value) > maxDocument {
		return ErrPayloadSize
	}
	if ttl <= 0 {
		return redisx.ErrNoTTL
	}
	c, err := r.current()
	if err != nil {
		return err
	}
	value, err = encode(value)
	if err != nil {
		return err
	}
	entryTTL := jitter(ttl)
	if len(value) > maxPayload {
		m := manifest{Token: uuid.NewString(), Parts: (len(value) + maxPayload - 1) / maxPayload, Size: len(value)}
		pipe := c.client.Raw().Pipeline()
		for i := range m.Parts {
			part := value[i*maxPayload : min((i+1)*maxPayload, len(value))]
			pipe.Set(ctx, c.client.Key("catalog-v1", key, "part", m.Token, strconv.Itoa(i)), part, entryTTL)
		}
		raw, _ := json.Marshal(m)
		// Publish the small manifest after all parts. Old incarnations expire
		// naturally; missing parts are a miss, never a partial response.
		pipe.Set(ctx, c.client.Key("catalog-v1", key), append(manifestHeader, raw...), entryTTL)
		_, err = pipe.Exec(ctx)
	} else {
		err = c.data.Set(ctx, key, value, entryTTL)
	}
	if err != nil {
		r.warning()
		return ErrUnavailable
	}
	return nil
}

func encode(raw []byte) ([]byte, error) {
	if len(raw) > maxDocument {
		return nil, ErrPayloadSize
	}
	if len(raw) > 4096 {
		var out bytes.Buffer
		out.Write(gzipHeader)
		writer, err := gzip.NewWriterLevel(&out, gzip.BestSpeed)
		if err != nil {
			return nil, err
		}
		if _, err := writer.Write(raw); err != nil {
			return nil, err
		}
		if err := writer.Close(); err != nil {
			return nil, err
		}
		if out.Len() < len(raw)+len(plainHeader) {
			return out.Bytes(), nil
		}
	}
	out := make([]byte, 0, len(plainHeader)+len(raw))
	out = append(out, plainHeader...)
	return append(out, raw...), nil
}

func decode(encoded []byte) ([]byte, error) {
	if bytes.HasPrefix(encoded, plainHeader) {
		if len(encoded)-len(plainHeader) > maxDocument {
			return nil, ErrPayloadSize
		}
		return encoded[len(plainHeader):], nil
	}
	if !bytes.HasPrefix(encoded, gzipHeader) {
		return nil, errors.New("invalid catalog cache envelope")
	}
	reader, err := gzip.NewReader(bytes.NewReader(encoded[len(gzipHeader):]))
	if err != nil {
		return nil, err
	}
	defer func() { _ = reader.Close() }()
	value, err := io.ReadAll(io.LimitReader(reader, maxDocument+1))
	if len(value) > maxDocument {
		return nil, ErrPayloadSize
	}
	return value, err
}

func (r *Redis) Acquire(ctx context.Context, key, token string, ttl time.Duration) (bool, error) {
	if ttl <= 0 {
		return false, redisx.ErrNoTTL
	}
	c, err := r.current()
	if err != nil {
		return false, err
	}
	return c.client.Raw().SetNX(ctx, c.client.Key("catalog-v1", "lock", key), token, jitter(ttl)).Result()
}

const releaseScript = `if redis.call('GET', KEYS[1]) == ARGV[1] then return redis.call('DEL', KEYS[1]) else return 0 end`

func (r *Redis) Release(ctx context.Context, key, token string) error {
	c, err := r.current()
	if err != nil {
		return err
	}
	return c.client.Raw().Eval(ctx, releaseScript, []string{c.client.Key("catalog-v1", "lock", key)}, token).Err()
}

func jitter(ttl time.Duration) time.Duration {
	return max(time.Millisecond, ttl-time.Duration(rand.Float64()*0.1*float64(ttl)))
}

var _ catalog.Cache = (*Redis)(nil)
