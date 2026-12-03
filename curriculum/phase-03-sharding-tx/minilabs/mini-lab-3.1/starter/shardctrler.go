package minilab

import (
	"sync"

	"distsys.studio/curriculum/pkg/simnet"
)

const NShards = 10

type Config struct {
	Num    int
	Shards [NShards]int
	Groups map[int][]string
}

type JoinArgs struct {
	Servers map[int][]string
}
type JoinReply struct{}

type LeaveArgs struct {
	GIDs []int
}
type LeaveReply struct{}

type QueryArgs struct {
	Num int
}
type QueryReply struct {
	Config Config
}

// ShardController maintains versioned cluster configurations over simnet.
type ShardController struct {
	mu      sync.Mutex
	tracer  *simnet.Tracer
	configs []Config
}

func NewShardController(tracer *simnet.Tracer) *ShardController {
	initCfg := Config{Num: 0, Groups: make(map[int][]string)}
	return &ShardController{
		tracer:  tracer,
		configs: []Config{initCfg},
	}
}

// Join adds new replica groups and deterministically rebalances NShards with minimal movement.
//
// LAB EXERCISE: Clone previous Groups, merge args.Servers, sort GIDs deterministically
// (never iterate Go maps directly to decide shard order!), and append Config{Num: prev.Num + 1}.
func (sc *ShardController) Join(args *JoinArgs, reply *JoinReply) {
	sc.mu.Lock()
	defer sc.mu.Unlock()
}

// Leave removes args.GIDs and redistributes their shards evenly across remaining groups.
func (sc *ShardController) Leave(args *LeaveArgs, reply *LeaveReply) {
	sc.mu.Lock()
	defer sc.mu.Unlock()
}

// Query returns configuration Num (or the latest configuration when Num < 0 or >= len(configs)).
func (sc *ShardController) Query(args *QueryArgs, reply *QueryReply) {
	sc.mu.Lock()
	defer sc.mu.Unlock()
	reply.Config = sc.configs[len(sc.configs)-1]
}
