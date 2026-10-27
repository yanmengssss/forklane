package queue

import (
	"context"
	"fmt"
	"time"

	"github.com/redis/go-redis/v9"
)

const slotTTL = 180 * time.Second

var acquireScript = redis.NewScript(`
redis.call('ZREMRANGEBYSCORE', KEYS[1], '-inf', ARGV[1])
redis.call('ZREMRANGEBYSCORE', KEYS[2], '-inf', ARGV[1])
if redis.call('ZSCORE', KEYS[1], ARGV[2]) then return 0 end
if redis.call('ZCARD', KEYS[1]) >= tonumber(ARGV[3]) then return -1 end
if redis.call('ZCARD', KEYS[2]) >= tonumber(ARGV[4]) then return -2 end
redis.call('ZADD', KEYS[1], ARGV[5], ARGV[2])
redis.call('ZADD', KEYS[2], ARGV[5], ARGV[2])
redis.call('EXPIRE', KEYS[1], 3600)
redis.call('EXPIRE', KEYS[2], 3600)
return 1`)

var renewScript = redis.NewScript(`
if not redis.call('ZSCORE', KEYS[1], ARGV[1]) or not redis.call('ZSCORE', KEYS[2], ARGV[1]) then return 0 end
redis.call('ZADD', KEYS[1], ARGV[2], ARGV[1])
redis.call('ZADD', KEYS[2], ARGV[2], ARGV[1])
return 1`)

var releaseScript = redis.NewScript(`
redis.call('ZREM', KEYS[1], ARGV[1])
redis.call('ZREM', KEYS[2], ARGV[1])
return 1`)

type Slots struct {
	client      *redis.Client
	globalLimit int
	userLimit   int
}

// NewSlots verifies the Redis connection used for temporary concurrency reservations.
func NewSlots(ctx context.Context, url string, globalLimit, userLimit int) (*Slots, error) {
	options, err := redis.ParseURL(url)
	if err != nil {
		return nil, err
	}
	client := redis.NewClient(options)
	if err = client.Ping(ctx).Err(); err != nil {
		client.Close()
		return nil, err
	}
	if globalLimit < 1 || userLimit < 1 {
		client.Close()
		return nil, fmt.Errorf("queue limits must be positive")
	}
	return &Slots{client: client, globalLimit: globalLimit, userLimit: userLimit}, nil
}

// Close releases the Redis connection pool.
func (s *Slots) Close() error { return s.client.Close() }

// Acquire reserves global and user capacity atomically for one job cycle.
func (s *Slots) Acquire(ctx context.Context, jobID string, epoch int64, owner string) (bool, error) {
	now := time.Now().UnixMilli()
	value, err := acquireScript.Run(ctx, s.client, slotKeys(owner), now, slotMember(jobID, epoch), s.globalLimit, s.userLimit, now+slotTTL.Milliseconds()).Int64()
	return value == 1, err
}

// Renew extends only a capacity reservation that still belongs to this cycle.
func (s *Slots) Renew(ctx context.Context, jobID string, epoch int64, owner string) error {
	value, err := renewScript.Run(ctx, s.client, slotKeys(owner), slotMember(jobID, epoch), time.Now().Add(slotTTL).UnixMilli()).Int64()
	if err != nil {
		return err
	}
	if value != 1 {
		return fmt.Errorf("queue capacity reservation lost")
	}
	return nil
}

// Release removes only this job cycle from the global and user reservations.
func (s *Slots) Release(ctx context.Context, jobID string, epoch int64, owner string) error {
	return releaseScript.Run(ctx, s.client, slotKeys(owner), slotMember(jobID, epoch)).Err()
}

// slotKeys returns the two Redis sets governed by one atomic capacity decision.
func slotKeys(owner string) []string {
	return []string{"forklane:slots:global", "forklane:slots:user:" + owner}
}

// slotMember fences an old execution cycle from a retried task.
func slotMember(jobID string, epoch int64) string { return fmt.Sprintf("%s:%d", jobID, epoch) }
