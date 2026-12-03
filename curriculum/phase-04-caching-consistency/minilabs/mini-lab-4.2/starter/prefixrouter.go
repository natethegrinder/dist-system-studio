package minilab

import (
	"sort"
	"sync"

	"distsys.studio/curriculum/pkg/simnet"
)

type RouteRequest struct {
	RequestID    string
	TokenBlocks  []string
	HitWeight    int
	QueuePenalty int
}

type RouteReply struct {
	WorkerID      string
	MatchedBlocks int
	Score         int
}

type WorkerHeartbeat struct {
	WorkerID       string
	QueueDepth     int
	CachedPrefixes [][]string
}

type HeartbeatAck struct{}

type PrefixRouter struct {
	mu      sync.Mutex
	tracer  *simnet.Tracer
	workers map[string]WorkerHeartbeat
}

func NewPrefixRouter(tracer *simnet.Tracer) *PrefixRouter {
	return &PrefixRouter{
		tracer:  tracer,
		workers: make(map[string]WorkerHeartbeat),
	}
}

func (pr *PrefixRouter) UpdateWorker(hb *WorkerHeartbeat, ack *HeartbeatAck) {
	pr.mu.Lock()
	defer pr.mu.Unlock()
	pr.workers[hb.WorkerID] = *hb
}

// LAB EXERCISE: Score each worker by (matchedPrefixBlocks * HitWeight) - (QueueDepth * QueuePenalty),
// optimistic-insert the routed prefix + increment QueueDepth, and return the best replica!
func (pr *PrefixRouter) Route(req *RouteRequest, reply *RouteReply) {
	pr.mu.Lock()
	defer pr.mu.Unlock()

	ids := make([]string, 0, len(pr.workers))
	for id := range pr.workers {
		ids = append(ids, id)
	}
	sort.Strings(ids)
	if len(ids) > 0 {
		reply.WorkerID = ids[0]
	}
}
