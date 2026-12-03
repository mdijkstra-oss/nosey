package platform_test

import (
	"testing"

	"github.com/mdijkstra-oss/nosey/backend/internal/platform"
)

func TestKeyedLimiterAllowsBurstPerKey(t *testing.T) {
	// 📦 Given a limiter with a burst of 3 and no refill to speak of
	lim := platform.NewKeyedLimiter(0.001, 3)

	// ⚡ When one key takes 4 tokens and another key takes 1
	var first []bool
	for range 4 {
		first = append(first, lim.Allow("a"))
	}
	other := lim.Allow("b")

	// ✅ Then the fourth call is refused and the other key is not affected
	if !first[0] || !first[1] || !first[2] || first[3] {
		t.Errorf("key a = %v, want [true true true false]", first)
	}
	if !other {
		t.Error("key b refused")
	}
}
