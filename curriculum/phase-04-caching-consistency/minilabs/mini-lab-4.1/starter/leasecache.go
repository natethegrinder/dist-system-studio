package minilab

import (
	"sync"
	"time"

	"distsys.studio/curriculum/pkg/simnet"
)

const (
	CacheHit     = "HIT"
	CacheMiss    = "MISS_GRANTED_LEASE"
	CacheHotMiss = "HOT_MISS_RETRY"
)

type LeaseGetArgs struct {
	Key string
}

type LeaseGetReply struct {
	Status     string
	Value      string
	LeaseToken uint64
}

type LeaseSetArgs struct {
	Key        string
	Value      string
	LeaseToken uint64
}

type LeaseSetReply struct {
	Stored bool
}

type InvalidateArgs struct {
	Key string
}
type InvalidateReply struct{}

type leaseGrant struct {
	token     uint64
	expiresAt time.Time
}

type LeaseCache struct {
	mu       sync.Mutex
	tracer   *simnet.Tracer
	cooldown time.Duration
	nextTok  uint64
	items    map[string]string
	leases   map[string]leaseGrant
}

func NewLeaseCache(cooldown time.Duration, tracer *simnet.Tracer) *LeaseCache {
	return &LeaseCache{
		tracer:   tracer,
		cooldown: cooldown,
		items:    make(map[string]string),
		leases:   make(map[string]leaseGrant),
	}
}

// LAB EXERCISE: Grant a lease token on miss, or return CacheHotMiss while cooldown is active.
func (lc *LeaseCache) Get(args *LeaseGetArgs, reply *LeaseGetReply) {
	lc.mu.Lock()
	defer lc.mu.Unlock()
	if val, ok := lc.items[args.Key]; ok {
		reply.Status = CacheHit
		reply.Value = val
		return
	}
	reply.Status = CacheMiss
	reply.LeaseToken = 1
}

// LAB EXERCISE: Store Value ONLY if args.LeaseToken matches the active un-invalidated lease!
func (lc *LeaseCache) SetWithLease(args *LeaseSetArgs, reply *LeaseSetReply) {
	lc.mu.Lock()
	defer lc.mu.Unlock()
	lc.items[args.Key] = args.Value
	reply.Stored = true
}

// LAB EXERCISE: Evict key AND revoke any active lease so slow writers cannot install stale DB reads.
func (lc *LeaseCache) Invalidate(args *InvalidateArgs, reply *InvalidateReply) {
	lc.mu.Lock()
	defer lc.mu.Unlock()
	delete(lc.items, args.Key)
}
