package pagecache

import (
	"context"
	"encoding/binary"
	"errors"
	"log/slog"
	"strconv"
	"sync"
	"sync/atomic"
	"time"

	"github.com/valkey-io/valkey-go"

	"github.com/rubrel/rubrel/core/shared"
)

// Valkey is the page cache that instances share (ADR 0083): a page one of them rendered is served by all,
// and a purge, which follows a write on whichever instance took it, reaches all. Nothing lives in the
// process but the rebuilds in progress.
//
// Each item is a key holding the page, with the hard TTL as its expiry: how long ago it was stored is the
// hard TTL less what is left of it, so no instance's clock is read. Each tag is a set of the keys it
// tags. Purges are counted in one more key, which a rebuild reads before it starts and a store checks
// before it writes, in one script: a page rendered while a purge ran on another instance is never kept.
//
// The server must be a single Valkey (or Sentinel): a script touches the keys of several tags at once.
//
// A Valkey that does not answer is a miss, and nothing is stored: pages are rendered for every request
// until it is back, which is slower and never stale. The server's /ready reports it.
type Valkey struct {
	conn   *shared.Conn
	cfg    Config
	prefix string
	flights

	hits, staleHits, misses, purged atomic.Int64

	mu     sync.Mutex
	warned time.Time
}

// ValkeyConfig is Config and the namespace of the keys.
type ValkeyConfig struct {
	Config
	// Prefix is put before every key, so that deployments can share a server. Default "rubrel:pc:".
	Prefix string
}

// opTimeout bounds one command: a cache that is slow is worse than none.
const opTimeout = 500 * time.Millisecond

// NewValkey returns the cache on conn. MaxBytes is the server's to enforce (maxmemory and its eviction
// policy), not this process's.
func NewValkey(conn *shared.Conn, cfg ValkeyConfig) *Valkey {
	if cfg.SoftTTL <= 0 {
		cfg.SoftTTL = time.Minute
	}
	if cfg.HardTTL <= 0 {
		cfg.HardTTL = time.Hour
	}
	if cfg.Prefix == "" {
		cfg.Prefix = "rubrel:pc:"
	}
	return &Valkey{conn: conn, cfg: cfg.Config, prefix: cfg.Prefix}
}

func (v *Valkey) itemKey(key string) string { return v.prefix + "i:" + key }
func (v *Valkey) tagKey(tag string) string  { return v.prefix + "t:" + tag }
func (v *Valkey) epochKey() string          { return v.prefix + "epoch" }

func (v *Valkey) failed(op string, err error) {
	v.mu.Lock()
	defer v.mu.Unlock()
	if time.Since(v.warned) >= 30*time.Second {
		v.warned = time.Now()
		slog.Warn("the shared page cache does not answer: pages are rendered without it", "operation", op, "error", err)
	}
}

// Get returns the page under key. The item and its remaining life come in one round trip.
func (v *Valkey) Get(key string) (Item, State) {
	ctx, cancel := context.WithTimeout(context.Background(), opTimeout)
	defer cancel()
	c := v.conn.Client
	answers := c.DoMulti(ctx, c.B().Get().Key(v.itemKey(key)).Build(), c.B().Pttl().Key(v.itemKey(key)).Build())
	data, err := answers[0].AsBytes()
	if valkey.IsValkeyNil(err) {
		v.misses.Add(1)
		return Item{}, Miss
	}
	left, ttlErr := answers[1].AsInt64()
	if err != nil || ttlErr != nil {
		v.failed("get", errors.Join(err, ttlErr))
		v.misses.Add(1)
		return Item{}, Miss
	}
	item, err := decode(data)
	if err != nil {
		v.failed("get", err)
		v.misses.Add(1)
		return Item{}, Miss
	}
	if v.cfg.HardTTL-time.Duration(left)*time.Millisecond >= v.cfg.SoftTTL {
		v.staleHits.Add(1)
		return item, Stale
	}
	v.hits.Add(1)
	return item, Fresh
}

// Build is Store.Build.
func (v *Valkey) Build(ctx context.Context, key string, rebuild func(context.Context) (Item, error)) (Item, error) {
	return v.build(ctx, key, rebuild, v)
}

func (v *Valkey) readEpoch(ctx context.Context) (int64, error) {
	ctx, cancel := context.WithTimeout(ctx, opTimeout)
	defer cancel()
	n, err := v.conn.Client.Do(ctx, v.conn.Client.B().Get().Key(v.epochKey()).Build()).AsInt64()
	if valkey.IsValkeyNil(err) {
		return 0, nil
	}
	if err != nil {
		v.failed("epoch", err)
	}
	return n, err
}

// storeScript writes the page and adds it to the sets of its tags, if no purge ran since epoch was read.
var storeScript = valkey.NewLuaScript(`
if (redis.call('GET', KEYS[1]) or '0') ~= ARGV[1] then return 0 end
redis.call('SET', KEYS[2], ARGV[3], 'PX', ARGV[2])
for i = 4, #ARGV do
  redis.call('SADD', ARGV[i], KEYS[2])
  redis.call('PEXPIRE', ARGV[i], ARGV[2])
end
return 1`)

func (v *Valkey) setUnlessPurged(ctx context.Context, key string, item Item, epoch int64) {
	ctx, cancel := context.WithTimeout(ctx, opTimeout)
	defer cancel()
	args := []string{strconv.FormatInt(epoch, 10), strconv.FormatInt(v.cfg.HardTTL.Milliseconds(), 10), string(encode(item))}
	for _, tag := range item.Tags {
		args = append(args, v.tagKey(tag))
	}
	if err := storeScript.Exec(ctx, v.conn.Client, []string{v.epochKey(), v.itemKey(key)}, args).Error(); err != nil {
		v.failed("set", err)
	}
}

// Remove drops the item under key, if any.
func (v *Valkey) Remove(ctx context.Context, key string) {
	ctx, cancel := context.WithTimeout(ctx, opTimeout)
	defer cancel()
	if err := v.conn.Client.Do(ctx, v.conn.Client.B().Del().Key(v.itemKey(key)).Build()).Error(); err != nil {
		v.failed("remove", err)
	}
}

// purgeScript counts the purge, then removes every page of the tags and their sets.
var purgeScript = valkey.NewLuaScript(`
redis.call('INCR', KEYS[1])
local removed = 0
for i = 1, #ARGV do
  for _, key in ipairs(redis.call('SMEMBERS', ARGV[i])) do
    removed = removed + redis.call('DEL', key)
  end
  redis.call('DEL', ARGV[i])
end
return removed`)

// purgeTries is how often a purge is tried: one that is lost leaves stale pages on every instance, until
// their hard TTL, so it is worth a few more tries than a read.
const purgeTries = 3

// Purge removes every item tagged with any of the tags, whatever its age, and returns how many. When the
// server cannot be reached it is tried again, and the failure is logged as an error: pages are stale
// until their hard TTL.
func (v *Valkey) Purge(tags ...string) int {
	keys := make([]string, len(tags))
	for i, tag := range tags {
		keys[i] = v.tagKey(tag)
	}
	var err error
	for try := range purgeTries {
		if try > 0 {
			time.Sleep(time.Duration(try) * 100 * time.Millisecond)
		}
		ctx, cancel := context.WithTimeout(context.Background(), opTimeout)
		var n int64
		n, err = purgeScript.Exec(ctx, v.conn.Client, []string{v.epochKey()}, keys).AsInt64()
		cancel()
		if err == nil {
			v.purged.Add(n)
			return int(n)
		}
	}
	slog.Error("pages could not be purged from the shared cache: they stay until their hard TTL", "tags", tags, "error", err)
	return 0
}

// Stats are this instance's counters; the server knows how many pages it holds.
func (v *Valkey) Stats() Stats {
	return Stats{Hits: v.hits.Load(), StaleHits: v.staleHits.Load(), Misses: v.misses.Load(), Purged: v.purged.Load(),
		Rebuilds: v.rebuilds.Load(), RebuildFailures: v.failures.Load()}
}

// The stored form: status, then the length-prefixed content type, location and tags, then the body.
func encode(item Item) []byte {
	b := binary.AppendVarint(nil, int64(item.Status))
	b = appendString(b, item.ContentType)
	b = appendString(b, item.Location)
	b = binary.AppendUvarint(b, uint64(len(item.Tags)))
	for _, tag := range item.Tags {
		b = appendString(b, tag)
	}
	return append(b, item.Body...)
}

func appendString(b []byte, s string) []byte {
	return append(binary.AppendUvarint(b, uint64(len(s))), s...)
}

var errCorrupt = errors.New("stored page is not readable")

func decode(b []byte) (Item, error) {
	var item Item
	var ok bool
	status, n := binary.Varint(b)
	if n <= 0 {
		return item, errCorrupt
	}
	item.Status, b = int(status), b[n:]
	if item.ContentType, b, ok = readString(b); !ok {
		return item, errCorrupt
	}
	if item.Location, b, ok = readString(b); !ok {
		return item, errCorrupt
	}
	count, b, ok := readUvarint(b)
	if !ok || count > uint64(len(b)) {
		return item, errCorrupt
	}
	for range count {
		var tag string
		if tag, b, ok = readString(b); !ok {
			return item, errCorrupt
		}
		item.Tags = append(item.Tags, tag)
	}
	item.Body = b
	return item, nil
}

func readUvarint(b []byte) (uint64, []byte, bool) {
	n, size := binary.Uvarint(b)
	if size <= 0 {
		return 0, b, false
	}
	return n, b[size:], true
}

func readString(b []byte) (string, []byte, bool) {
	n, rest, ok := readUvarint(b)
	if !ok || n > uint64(len(rest)) {
		return "", b, false
	}
	return string(rest[:n]), rest[n:], true
}
