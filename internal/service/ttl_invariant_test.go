package service

import (
	"testing"
	"time"

	svcredis "github.com/trogers1052/context-service/internal/redis"
)

// The invariant these tests protect:
//
// `market:context` is republished on a heartbeat when nothing has changed, and
// it carries a Redis TTL as a dead-publisher backstop. If the TTL is not
// comfortably longer than the heartbeat, the key expires *before* the next
// republish and goes missing on every cycle in a steady market.
//
// That is not theoretical: TTL and heartbeat were both exactly 5 minutes, so
// the key vanished for a moment every cycle and pipeline-watchdog paged a false
// "PIPELINE STALLED — the decision-engine and break-glass are blind" four times
// on 2026-08-17 while the pipeline was healthy. Alert fatigue on that channel is
// a capital-protection risk, since it trains the trader to ignore a real stall.

// minTTLRatio is the safety factor between the TTL and the heartbeat. 3x leaves
// room for the publish-throttle window and a slow macro fetch without ever
// letting the key lapse.
const minTTLRatio = 3

func TestContextTTLExceedsHeartbeat(t *testing.T) {
	if svcredis.ContextTTL < minTTLRatio*HeartbeatPublishInterval {
		t.Fatalf(
			"redis.ContextTTL (%v) must be at least %dx service.HeartbeatPublishInterval (%v); "+
				"otherwise market:context expires before the heartbeat republishes it and "+
				"pipeline-watchdog reports false stalls",
			svcredis.ContextTTL, minTTLRatio, HeartbeatPublishInterval,
		)
	}
}

// TestContextTTLSurvivesADelayedHeartbeat models the exact failure: the
// heartbeat only becomes *eligible* after HeartbeatPublishInterval elapses, and
// then waits for the next publish-throttle slot. The key must still be alive at
// that moment.
func TestContextTTLSurvivesADelayedHeartbeat(t *testing.T) {
	const publishThrottle = 30 * time.Second // ContextService.publishInterval

	// Worst realistic case: heartbeat becomes eligible, then misses a throttle
	// slot, then the macro/sentiment fetch is slow.
	const slowFetchAllowance = 30 * time.Second
	worstCaseRepublish := HeartbeatPublishInterval + publishThrottle + slowFetchAllowance

	if svcredis.ContextTTL <= worstCaseRepublish {
		t.Fatalf(
			"redis.ContextTTL (%v) must outlive the worst-case republish delay (%v); "+
				"at or below it, market:context is missing for the gap and the watchdog pages",
			svcredis.ContextTTL, worstCaseRepublish,
		)
	}
}

// TestHeartbeatIsNotDegenerate guards the other direction: a heartbeat longer
// than the TTL can never keep the key alive, and a zero heartbeat would publish
// on every message.
func TestHeartbeatIsNotDegenerate(t *testing.T) {
	if HeartbeatPublishInterval <= 0 {
		t.Fatalf("HeartbeatPublishInterval must be positive, got %v", HeartbeatPublishInterval)
	}
	if HeartbeatPublishInterval >= svcredis.ContextTTL {
		t.Fatalf(
			"HeartbeatPublishInterval (%v) must be shorter than redis.ContextTTL (%v)",
			HeartbeatPublishInterval, svcredis.ContextTTL,
		)
	}
}
