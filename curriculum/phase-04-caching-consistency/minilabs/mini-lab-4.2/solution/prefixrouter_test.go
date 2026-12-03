package minilab

import (
	"testing"

	"distsys.studio/curriculum/pkg/simnet"
)

func TestLongestPrefixAffinityRouting(t *testing.T) {
	net := simnet.NewNetwork()
	defer net.Close()

	router := NewPrefixRouter(net.Tracer())
	net.Register("router", router)
	cli := net.Endpoint("gateway", "router")

	cli.Call("PrefixRouter.UpdateWorker", &WorkerHeartbeat{
		WorkerID:       "gpu-0",
		QueueDepth:     1,
		CachedPrefixes: [][]string{{"sys-v1", "rag-doc-A"}},
	}, &HeartbeatAck{})
	cli.Call("PrefixRouter.UpdateWorker", &WorkerHeartbeat{
		WorkerID:       "gpu-1",
		QueueDepth:     1,
		CachedPrefixes: [][]string{{"sys-v1", "rag-doc-B", "tools-schema"}},
	}, &HeartbeatAck{})

	var rep RouteReply
	cli.Call("PrefixRouter.Route", &RouteRequest{
		RequestID:    "req-1",
		TokenBlocks:  []string{"sys-v1", "rag-doc-B", "tools-schema", "user-q1"},
		HitWeight:    10,
		QueuePenalty: 5,
	}, &rep)

	if rep.WorkerID != "gpu-1" || rep.MatchedBlocks != 3 {
		t.Fatalf("expected routing to gpu-1 with 3 matched KV blocks, got %+v", rep)
	}
}

func TestLoadBalanceSpilloverWhenHotReplicaSaturated(t *testing.T) {
	net := simnet.NewNetwork()
	defer net.Close()

	router := NewPrefixRouter(net.Tracer())
	net.Register("router", router)
	cli := net.Endpoint("gateway", "router")

	// gpu-0 has 2 matching prefix blocks (2*10 = +20) but deep queue of 8 (-48) => score -28.
	cli.Call("PrefixRouter.UpdateWorker", &WorkerHeartbeat{
		WorkerID:       "gpu-0",
		QueueDepth:     8,
		CachedPrefixes: [][]string{{"sys-v1", "doc-hot"}},
	}, &HeartbeatAck{})
	// gpu-1 has 0 matching blocks (0) and empty queue (0) => score 0!
	cli.Call("PrefixRouter.UpdateWorker", &WorkerHeartbeat{
		WorkerID:       "gpu-1",
		QueueDepth:     0,
		CachedPrefixes: nil,
	}, &HeartbeatAck{})

	var rep RouteReply
	cli.Call("PrefixRouter.Route", &RouteRequest{
		RequestID:    "req-burst",
		TokenBlocks:  []string{"sys-v1", "doc-hot", "q9"},
		HitWeight:    10,
		QueuePenalty: 6,
	}, &rep)

	if rep.WorkerID != "gpu-1" {
		t.Fatalf("expected overloaded prefix replica gpu-0 to spill over to idle gpu-1, got %+v", rep)
	}
}
