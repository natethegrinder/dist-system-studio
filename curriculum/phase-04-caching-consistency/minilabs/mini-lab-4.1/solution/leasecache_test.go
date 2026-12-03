package minilab

import (
	"testing"
	"time"

	"distsys.studio/curriculum/pkg/simnet"
)

func TestPreventStaleSetAfterInvalidate(t *testing.T) {
	net := simnet.NewNetwork()
	defer net.Close()

	lc := NewLeaseCache(100*time.Millisecond, net.Tracer())
	net.Register("cache", lc)
	reader := net.Endpoint("web-reader", "cache")
	writer := net.Endpoint("db-writer", "cache")

	// 1. Reader misses and gets lease token #1, reads v1 from DB.
	var g1 LeaseGetReply
	reader.Call("LeaseCache.Get", &LeaseGetArgs{Key: "user:42"}, &g1)
	if g1.Status != CacheMiss || g1.LeaseToken == 0 {
		t.Fatalf("expected CacheMiss with non-zero lease, got %+v", g1)
	}

	// 2. Concurrent writer updates DB to v2 and invalidates cache BEFORE reader finishes Set!
	writer.Call("LeaseCache.Invalidate", &InvalidateArgs{Key: "user:42"}, &InvalidateReply{})

	// 3. Slow reader attempts SetWithLease using invalidated token: MUST BE REJECTED!
	var s1 LeaseSetReply
	reader.Call("LeaseCache.SetWithLease", &LeaseSetArgs{
		Key:        "user:42",
		Value:      "v1-stale",
		LeaseToken: g1.LeaseToken,
	}, &s1)
	if s1.Stored {
		t.Fatalf("stale-set bug! invalidated lease token was allowed to populate cache")
	}

	// 4. Subsequent reader misses cleanly, gets fresh lease, and populates v2.
	var g2 LeaseGetReply
	reader.Call("LeaseCache.Get", &LeaseGetArgs{Key: "user:42"}, &g2)
	if g2.Status != CacheMiss || g2.LeaseToken <= g1.LeaseToken {
		t.Fatalf("expected fresh monotonic lease token after invalidate, got %+v", g2)
	}
	reader.Call("LeaseCache.SetWithLease", &LeaseSetArgs{
		Key:        "user:42",
		Value:      "v2-fresh",
		LeaseToken: g2.LeaseToken,
	}, &s1)
	if !s1.Stored {
		t.Fatalf("expected valid lease SetWithLease to store v2-fresh")
	}
}

func TestThunderingHerdCooldown(t *testing.T) {
	net := simnet.NewNetwork()
	defer net.Close()

	lc := NewLeaseCache(120*time.Millisecond, net.Tracer())
	net.Register("cache", lc)
	c1 := net.Endpoint("c1", "cache")
	c2 := net.Endpoint("c2", "cache")

	var r1, r2 LeaseGetReply
	c1.Call("LeaseCache.Get", &LeaseGetArgs{Key: "hot-weights"}, &r1)
	c2.Call("LeaseCache.Get", &LeaseGetArgs{Key: "hot-weights"}, &r2)

	if r1.Status != CacheMiss {
		t.Fatalf("first miss should receive lease, got %s", r1.Status)
	}
	if r2.Status != CacheHotMiss {
		t.Fatalf("concurrent miss during cooldown should get CacheHotMiss to prevent thundering herd, got %s", r2.Status)
	}
}
