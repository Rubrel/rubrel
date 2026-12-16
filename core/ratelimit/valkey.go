package ratelimit

import (
	"context"
	"fmt"
	"strconv"
	"time"

	"github.com/valkey-io/valkey-go"

	"github.com/rubrel/rubrel/core/shared"
)

// Every operation is one script, so that two instances counting the same client at once cannot both
// read the old count. Scripts take the time from the server (TIME), never from an instance, whose clock
// may differ from the others'. Durations are microseconds, integers written with %d: a float would
// lose digits on the way back to a string.
var (
	// bucketScript is the generic cell rate algorithm of Memory.Bucket.
	bucketScript = valkey.NewLuaScript(`
local t = redis.call('TIME')
local now = t[1] * 1000000 + t[2]
local interval, burst = tonumber(ARGV[1]), tonumber(ARGV[2])
local tat = tonumber(redis.call('GET', KEYS[1]) or now)
if tat < now then tat = now end
local next = tat + interval
local allowed = next - burst * interval
if now < allowed then return allowed - now end
redis.call('SET', KEYS[1], string.format('%d', next), 'PX', math.ceil((next - now) / 1000) + 1)
return 0`)

	// takeScript is Memory.Take: a counter that lives as long as its window.
	takeScript = valkey.NewLuaScript(`
local n = tonumber(redis.call('GET', KEYS[1]) or 0)
if n >= tonumber(ARGV[1]) then
  return math.max(redis.call('PTTL', KEYS[1]), 1) * 1000
end
if n == 0 and redis.call('EXISTS', KEYS[1]) == 0 then
  redis.call('SET', KEYS[1], 1, 'PX', ARGV[2])
else
  redis.call('INCR', KEYS[1])
end
return 0`)

	giveBackScript = valkey.NewLuaScript(`
if tonumber(redis.call('GET', KEYS[1]) or 0) > 0 then redis.call('DECR', KEYS[1]) end
return 0`)

	lockedScript = valkey.NewLuaScript(`
local t = redis.call('TIME')
local now = t[1] * 1000000 + t[2]
local left = tonumber(redis.call('HGET', KEYS[1], 'until') or 0) - now
if left < 0 then left = 0 end
return left`)

	// failScript is Memory.Fail. The state lives as long as the longest lockout: a quiet Max forgets it.
	failScript = valkey.NewLuaScript(`
local t = redis.call('TIME')
local now = t[1] * 1000000 + t[2]
local failures, window, first, max = tonumber(ARGV[1]), tonumber(ARGV[2]), tonumber(ARGV[3]), tonumber(ARGV[4])
local h = redis.call('HMGET', KEYS[1], 'count', 'lockouts', 'last', 'until')
local count, lockouts, last, til = tonumber(h[1] or 0), tonumber(h[2] or 0), tonumber(h[3] or 0), tonumber(h[4] or 0)
if now - last > window then count = 0 end
if now - last > max then lockouts = 0 end
count = count + 1
last = now
if count >= failures then
  til = now + math.min(first * 2 ^ math.min(lockouts, 10), max)
  count = 0
  lockouts = lockouts + 1
end
redis.call('HSET', KEYS[1], 'count', count, 'lockouts', lockouts, 'last', string.format('%d', last), 'until', string.format('%d', til))
redis.call('PEXPIRE', KEYS[1], math.ceil(max / 1000) + 1)
return 0`)
)

// Valkey is the store several instances share.
type Valkey struct {
	conn *shared.Conn
	// prefix keeps this application's keys apart from whatever else uses the server.
	prefix string
}

// NewValkey returns a store on conn.
func NewValkey(conn *shared.Conn) *Valkey { return &Valkey{conn: conn, prefix: "rubrel:rl:"} }

func (v *Valkey) run(ctx context.Context, script *valkey.Lua, key string, args ...string) (int64, error) {
	n, err := script.Exec(ctx, v.conn.Client, []string{v.prefix + key}, args).AsInt64()
	if err != nil {
		return 0, fmt.Errorf("rate limit: %w", err)
	}
	return n, nil
}

func micros(d time.Duration) string { return strconv.FormatInt(d.Microseconds(), 10) }

func (v *Valkey) Bucket(ctx context.Context, key string, perMinute, burst int) (time.Duration, error) {
	wait, err := v.run(ctx, bucketScript, "b:"+key, micros(time.Minute/time.Duration(perMinute)), strconv.Itoa(burst))
	return time.Duration(wait) * time.Microsecond, err
}

func (v *Valkey) Take(ctx context.Context, key string, limit int, window time.Duration) (time.Duration, error) {
	wait, err := v.run(ctx, takeScript, "w:"+key, strconv.Itoa(limit), strconv.FormatInt(window.Milliseconds(), 10))
	return time.Duration(wait) * time.Microsecond, err
}

func (v *Valkey) GiveBack(ctx context.Context, key string) error {
	_, err := v.run(ctx, giveBackScript, "w:"+key)
	return err
}

func (v *Valkey) LockedOut(ctx context.Context, key string) (time.Duration, error) {
	left, err := v.run(ctx, lockedScript, "l:"+key)
	return time.Duration(left) * time.Microsecond, err
}

func (v *Valkey) Fail(ctx context.Context, key string, p Lockout) error {
	_, err := v.run(ctx, failScript, "l:"+key, strconv.Itoa(p.Failures), micros(p.Window), micros(p.First), micros(p.Max))
	return err
}

func (v *Valkey) Ping(ctx context.Context) error { return v.conn.Ping(ctx) }
