package minilab

import (
	"fmt"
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

// PrefixRouter implements cache-affinity + load-aware LLM serving dispatch.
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

func longestBlockMatch(req []string, cached [][]string) int {
	best := 0
	for _, seq := range cached {
		matched := 0
		for i := 0; i < len(req) && i < len(seq); i++ {
			if req[i] != seq[i] {
				break
			}
			matched++
		}
		if matched > best {
			best = matched
		}
	}
	return best
}

func (pr *PrefixRouter) UpdateWorker(hb *WorkerHeartbeat, ack *HeartbeatAck) {
	pr.mu.Lock()
	defer pr.mu.Unlock()
	pr.workers[hb.WorkerID] = *hb
}

func (pr *PrefixRouter) Route(req *RouteRequest, reply *RouteReply) {
	pr.mu.Lock()
	defer pr.mu.Unlock()

	ids := make([]string, 0, len(pr.workers))
	for id := range pr.workers {
		ids = append(ids, id)
	}
	sort.Strings(ids)

	hitW := req.HitWeight
	if hitW <= 0 {
		hitW = 10
	}
	qPen := req.QueuePenalty
	if qPen <= 0 {
		qPen = 6
	}

	bestID := ""
	bestScore := -1 << 30
	bestMatch := 0
	bestQueue := 1 << 30

	for _, id := range ids {
		w := pr.workers[id]
		matched := longestBlockMatch(req.TokenBlocks, w.CachedPrefixes)
		score := matched*hitW - w.QueueDepth*qPen
		if score > bestScore || (score == bestScore && w.QueueDepth < bestQueue) {
			bestID = id
			bestScore = score
			bestMatch = matched
			bestQueue = w.QueueDepth
		}
	}

	if bestID != "" {
		w := pr.workers[bestID]
		// Optimistically record routed prefix and increment in-flight queue depth
		// until next async worker heartbeat arrives!
		cp := make([]string, len(req.TokenBlocks))
		copy(cp, req.TokenBlocks)
		w.CachedPrefixes = append(w.CachedPrefixes, cp)
		w.QueueDepth++
		pr.workers[bestID] = w

		reply.WorkerID = bestID
		reply.MatchedBlocks = bestMatch
		reply.Score = bestScore

		if pr.tracer != nil {
			pr.tracer.EmitTask("sgl-router", bestID, "Route", bestMatch, "routed",
				fmt.Sprintf("%s -> %s (prefixHit=%d score=%d)", req.RequestID, bestID, bestMatch, bestScore))
		}
	}
}
