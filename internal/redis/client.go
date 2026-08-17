package redis

import (
	"context"
	"fmt"
	"log"
	"time"

	"github.com/redis/go-redis/v9"
	"github.com/trogers1052/trading-go-commons/redisx"
)

// maxAttempts is the total number of tries (initial + retries) for a Redis
// operation that fails with a connection-level error.
const maxAttempts = 4

// ContextTTL is how long a published market context stays readable in Redis.
//
// It MUST comfortably exceed the service's no-change heartbeat republish
// interval (service.HeartbeatPublishInterval). This used to be 5 minutes —
// exactly equal to that heartbeat — so in a steady market the key expired at
// T+5min while the republish only became eligible *after* T+5min. The key was
// therefore briefly missing on every single cycle, and up to ~30s (one
// publish-throttle window) when the republish slot was delayed.
//
// pipeline-watchdog polls for this key and pages when it is missing, so that
// race produced recurring false "PIPELINE STALLED — the decision-engine and
// break-glass are blind" alerts (4 on 2026-08-17 alone) while the pipeline was
// perfectly healthy.
//
// At 3x the heartbeat, normal jitter can never expire the key, while a
// genuinely dead publisher still goes missing within ~15 minutes and gets
// caught. service.TestContextTTLExceedsHeartbeat enforces the ratio.
const ContextTTL = 15 * time.Minute

// Client wraps the Redis client for context storage
type Client struct {
	client     *redis.Client
	contextKey string
}

// NewClient creates a new Redis client
func NewClient(host string, port int, password string, db int, contextKey string) *Client {
	client := redisx.NewClient(redisx.Options{
		Addr:         fmt.Sprintf("%s:%d", host, port),
		Password:     password,
		DB:           db,
		DialTimeout:  5 * time.Second,
		ReadTimeout:  3 * time.Second,
		WriteTimeout: 3 * time.Second,
		PoolSize:     5,
	})

	return &Client{
		client:     client,
		contextKey: contextKey,
	}
}

// Connect tests the Redis connection
func (c *Client) Connect(ctx context.Context) error {
	_, err := c.client.Ping(ctx).Result()
	if err != nil {
		return fmt.Errorf("failed to connect to Redis: %w", err)
	}
	log.Println("Connected to Redis")
	return nil
}

// Cmdable exposes the underlying go-redis client.
//
// Needed so the replay clock can read simulated time over the same connection
// the service already holds, rather than opening a second one.
func (c *Client) Cmdable() redis.Cmdable {
	return c.client
}

// PublishContext stores the market context in Redis
func (c *Client) PublishContext(ctx context.Context, contextJSON []byte) error {
	// TTL is the backstop that makes a dead publisher visible. It must outlive
	// the heartbeat republish interval — see ContextTTL.
	err := redisx.RetryOnConnectionError(ctx, func() error {
		return c.client.Set(ctx, c.contextKey, contextJSON, ContextTTL).Err()
	}, maxAttempts)
	if err != nil {
		return fmt.Errorf("failed to publish context to Redis: %w", err)
	}

	// Also publish to a channel for real-time subscribers
	pubErr := c.client.Publish(ctx, c.contextKey+":updates", contextJSON).Err()
	if pubErr != nil {
		log.Printf("Warning: failed to publish to Redis channel: %v", pubErr)
		// Don't return error - the key-based storage is more important
	}

	return nil
}

// GetContext retrieves the current market context from Redis
func (c *Client) GetContext(ctx context.Context) ([]byte, error) {
	var result []byte
	err := redisx.RetryOnConnectionError(ctx, func() error {
		val, getErr := c.client.Get(ctx, c.contextKey).Bytes()
		if getErr == redis.Nil {
			result = nil
			return nil // Not a connection error — no retry
		}
		if getErr != nil {
			return getErr
		}
		result = val
		return nil
	}, maxAttempts)
	if err != nil {
		return nil, fmt.Errorf("failed to get context from Redis: %w", err)
	}
	return result, nil
}

// Close closes the Redis connection
func (c *Client) Close() error {
	return c.client.Close()
}
