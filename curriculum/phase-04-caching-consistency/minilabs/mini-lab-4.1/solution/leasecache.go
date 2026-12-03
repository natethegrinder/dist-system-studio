package minilab

import (
	"fmt"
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

// LeaseCache implements Memcached-style lease tokens over simnet.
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

func (lc *LeaseCache) Get(args *LeaseGetArgs, reply *LeaseGetReply) {
	lc.mu.Lock()
	defer lc.mu.Unlock()

	if val, ok := lc.items[args.Key]; ok {
		reply.Status = CacheHit
		reply.Value = val
		return
	}

	now := time.Now()
	if g, ok := lc.leases[args.Key]; ok && now.Before(g.expiresAt) {
		reply.Status = CacheHotMiss
		return
	}

	lc.nextTok++
	tok := lc.nextTok
	lc.leases[args.Key] = leaseGrant{
		token:     tok,
		expiresAt: now.Add(lc.cooldown),
	}
	reply.Status = CacheMiss
	reply.LeaseToken = tok
	if lc.tracer != nil {
		lc.tracer.EmitNodeState("memcached", int(tok), "LeaseGranted", 0,
			fmt.Sprintf("Lease #%d granted for %s", tok, args.Key), nil)
	}
}

func (lc *LeaseCache) SetWithLease(args *LeaseSetArgs, reply *LeaseSetReply) {
	lc.mu.Lock()
	defer lc.mu.Unlock()

	g, ok := lc.leases[args.Key]
	if !ok || g.token != args.LeaseToken {
		reply.Stored = false
		if lc.tracer != nil {
			lc.tracer.EmitNodeState("memcached", int(args.LeaseToken), "StaleRejected", 0,
				fmt.Sprintf("Rejected stale SetWithLease #%d on %s", args.LeaseToken, args.Key), nil)
		}
		return
	}

	delete(lc.leases, args.Key)
	lc.items[args.Key] = args.Value
	reply.Stored = true
	if lc.tracer != nil {
		lc.tracer.EmitCommit("memcached", int(args.LeaseToken), int(args.LeaseToken),
			fmt.Sprintf("Cached %s=%q via lease #%d", args.Key, args.Value, args.LeaseToken))
	}
}

func (lc *LeaseCache) Invalidate(args *InvalidateArgs, reply *InvalidateReply) {
	lc.mu.Lock()
	defer lc.mu.Unlock()

	delete(lc.items, args.Key)
	delete(lc.leases, args.Key)
}
