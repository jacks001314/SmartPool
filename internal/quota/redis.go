package quota

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"time"

	"github.com/redis/go-redis/v9"
)

type Redis struct {
	client *redis.Client
}

func NewRedis(client *redis.Client) *Redis {
	return &Redis{client: client}
}

func (r *Redis) Ping(ctx context.Context) error {
	return r.client.Ping(ctx).Err()
}

var allowScript = redis.NewScript(`
local count = redis.call('INCR', KEYS[1])
if count == 1 then
  redis.call('EXPIRE', KEYS[1], ARGV[1])
end
return count
`)

func (r *Redis) Allow(ctx context.Context, scope, subject string, limit int, window time.Duration) (bool, error) {
	sum := sha256.Sum256([]byte(scope + "|" + subject))
	key := "auth:" + scope + ":" + hex.EncodeToString(sum[:])
	count, err := allowScript.Run(ctx, r.client, []string{key}, int(window.Seconds())).Int64()
	if err != nil {
		return false, fmt.Errorf("%w: %v", ErrUnavailable, err)
	}
	return count <= int64(limit), nil
}

var acquireScript = redis.NewScript(`
local rpmLimit = tonumber(ARGV[1])
local concLimit = tonumber(ARGV[2])
local requestID = ARGV[3]
local now = ARGV[4]
local reserve = tonumber(ARGV[5])
local hasBudget = ARGV[6] == '1'
local budgetLimit = tonumber(ARGV[7])
local reservationExpiry = ARGV[8]
local budgetExpiry = ARGV[9]

local function rollback()
  if rpmLimit > 0 then
    redis.call('DECR', KEYS[1])
  end
  if concLimit > 0 then
    redis.call('ZREM', KEYS[2], requestID)
  end
end

if rpmLimit > 0 then
  local count = tonumber(redis.call('GET', KEYS[1]) or '0')
  if count >= rpmLimit then
    return {-1, 'rpm', count}
  end
  redis.call('INCR', KEYS[1])
  redis.call('EXPIRE', KEYS[1], 120)
end

if concLimit > 0 then
  redis.call('ZREMRANGEBYSCORE', KEYS[2], '-inf', now - 3600)
  local count = redis.call('ZCARD', KEYS[2])
  if count >= concLimit then
    if rpmLimit > 0 then redis.call('DECR', KEYS[1]) end
    return {-2, 'concurrency', count}
  end
  redis.call('ZADD', KEYS[2], now, requestID)
  redis.call('EXPIRE', KEYS[2], 3600)
end

if hasBudget then
  local expired = redis.call('ZRANGEBYSCORE', KEYS[4], '-inf', now)
  for _, member in ipairs(expired) do
    local amount = tonumber(redis.call('HGET', KEYS[5], member) or '0')
    if amount > 0 then
      redis.call('HINCRBY', KEYS[3], 'reserved', -amount)
    end
    redis.call('HDEL', KEYS[5], member)
    redis.call('ZREM', KEYS[4], member)
  end
  local used = tonumber(redis.call('HGET', KEYS[3], 'used') or '0')
  local reserved = tonumber(redis.call('HGET', KEYS[3], 'reserved') or '0')
  if used + reserved + reserve > budgetLimit then
    rollback()
    return {-3, 'budget', used + reserved}
  end
  redis.call('HINCRBY', KEYS[3], 'reserved', reserve)
  redis.call('ZADD', KEYS[4], reservationExpiry, requestID)
  redis.call('HSET', KEYS[5], requestID, reserve)
  redis.call('EXPIREAT', KEYS[3], budgetExpiry)
  redis.call('EXPIREAT', KEYS[4], budgetExpiry)
  redis.call('EXPIREAT', KEYS[5], budgetExpiry)
end

return {0, 'ok', 0}
`)

var releaseScript = redis.NewScript(`
local requestID = ARGV[1]
local reserve = tonumber(ARGV[2])
local actual = tonumber(ARGV[3])
local hasBudget = ARGV[4] == '1'

redis.call('ZREM', KEYS[1], requestID)
if not hasBudget then
  return 1
end
local first = redis.call('SET', KEYS[5], '1', 'NX', 'EX', 900)
if not first then
  return 1
end
local amount = tonumber(redis.call('HGET', KEYS[4], requestID) or '0')
if amount > 0 then
  redis.call('HINCRBY', KEYS[2], 'reserved', -amount)
else
  redis.call('HINCRBY', KEYS[2], 'reserved', -reserve)
end
redis.call('HDEL', KEYS[4], requestID)
redis.call('ZREM', KEYS[3], requestID)
if actual < 0 then actual = 0 end
redis.call('HINCRBY', KEYS[2], 'used', actual)
return 1
`)

func (r *Redis) Acquire(ctx context.Context, request RequestLimit) (*Lease, error) {
	now := time.Now().UTC()
	window := now.Format("2006-01-02T15:04")
	budgetKey := "budget:" + request.TenantID + ":" + request.AccessKeyID + ":" + request.Month
	reservationKey := "budgetres:" + request.TenantID + ":" + request.AccessKeyID + ":" + request.Month
	amountKey := "budgetamt:" + request.TenantID + ":" + request.AccessKeyID + ":" + request.Month
	hasBudget := request.MonthlyBudget != nil
	budgetLimit := int64(0)
	if hasBudget {
		budgetLimit = *request.MonthlyBudget
	}
	monthStart, err := time.Parse("2006-01", request.Month)
	if err != nil {
		return nil, fmt.Errorf("%w: invalid month", ErrUnavailable)
	}
	budgetExpiry := monthStart.AddDate(0, 1, 0).Add(7 * 24 * time.Hour).Unix()
	result, err := acquireScript.Run(ctx, r.client,
		[]string{
			"rl:key:" + request.AccessKeyID + ":rpm:" + window,
			"conc:key:" + request.AccessKeyID,
			budgetKey,
			reservationKey,
			amountKey,
		},
		request.RPMLimit,
		request.ConcurrencyLimit,
		request.RequestID,
		now.Unix(),
		request.ReserveMicros,
		boolInt(hasBudget),
		budgetLimit,
		now.Add(15*time.Minute).Unix(),
		budgetExpiry,
	).Result()
	if err != nil {
		return nil, fmt.Errorf("%w: %v", ErrUnavailable, err)
	}
	values, ok := result.([]interface{})
	if !ok || len(values) < 2 {
		return nil, ErrUnavailable
	}
	code, _ := values[0].(int64)
	switch code {
	case 0:
		return &Lease{
			TenantID:       request.TenantID,
			AccessKeyID:    request.AccessKeyID,
			RequestID:      request.RequestID,
			Month:          request.Month,
			ReserveMicros:  request.ReserveMicros,
			HasBudget:      hasBudget,
			HasConcurrency: request.ConcurrencyLimit > 0,
		}, nil
	case -1:
		return nil, ErrRateLimited
	case -2:
		return nil, ErrConcurrency
	case -3:
		return nil, ErrBudgetExceeded
	default:
		return nil, ErrUnavailable
	}
}

func (r *Redis) Release(ctx context.Context, lease *Lease, actualMicros int64) error {
	if lease == nil || lease.RequestID == "" {
		return nil
	}
	budgetKey := "budget:" + lease.TenantID + ":" + lease.AccessKeyID + ":" + lease.Month
	reservationKey := "budgetres:" + lease.TenantID + ":" + lease.AccessKeyID + ":" + lease.Month
	amountKey := "budgetamt:" + lease.TenantID + ":" + lease.AccessKeyID + ":" + lease.Month
	doneKey := "budgetdone:" + lease.TenantID + ":" + lease.AccessKeyID + ":" + lease.Month + ":" + lease.RequestID
	_, err := releaseScript.Run(ctx, r.client,
		[]string{
			"conc:key:" + lease.AccessKeyID,
			budgetKey,
			reservationKey,
			amountKey,
			doneKey,
		},
		lease.RequestID,
		lease.ReserveMicros,
		actualMicros,
		boolInt(lease.HasBudget),
	).Result()
	if err != nil {
		return fmt.Errorf("%w: %v", ErrUnavailable, err)
	}
	return nil
}

func (r *Redis) Close() error { return r.client.Close() }

func boolInt(value bool) int {
	if value {
		return 1
	}
	return 0
}
