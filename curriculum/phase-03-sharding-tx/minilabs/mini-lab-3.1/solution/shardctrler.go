package minilab

import (
	"fmt"
	"sort"
	"sync"

	"distsys.studio/curriculum/pkg/simnet"
)

// NShards is the fixed number of logical keyspace partitions (mirrors MIT Lab 5).
const NShards = 10

// Config represents an immutable, versioned shard-to-replica-group assignment.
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

func cloneGroups(src map[int][]string) map[int][]string {
	dst := make(map[int][]string, len(src))
	for gid, srvs := range src {
		cp := make([]string, len(srvs))
		copy(cp, srvs)
		dst[gid] = cp
	}
	return dst
}

func rebalance(shards [NShards]int, groups map[int][]string) [NShards]int {
	if len(groups) == 0 {
		return [NShards]int{}
	}
	gids := make([]int, 0, len(groups))
	for gid := range groups {
		gids = append(gids, gid)
	}
	sort.Ints(gids)

	counts := make(map[int][]int)
	var unassigned []int
	for s, gid := range shards {
		if _, ok := groups[gid]; ok && gid != 0 {
			counts[gid] = append(counts[gid], s)
		} else {
			unassigned = append(unassigned, s)
		}
	}

	targetMin := NShards / len(gids)
	extra := NShards % len(gids)

	// Collect excess shards from groups exceeding their deterministic quota.
	for i, gid := range gids {
		quota := targetMin
		if i < extra {
			quota++
		}
		for len(counts[gid]) > quota {
			last := counts[gid][len(counts[gid])-1]
			counts[gid] = counts[gid][:len(counts[gid])-1]
			unassigned = append(unassigned, last)
		}
	}
	sort.Ints(unassigned)

	// Fill groups below their quota.
	var out [NShards]int
	cursor := 0
	for i, gid := range gids {
		quota := targetMin
		if i < extra {
			quota++
		}
		for len(counts[gid]) < quota && cursor < len(unassigned) {
			counts[gid] = append(counts[gid], unassigned[cursor])
			cursor++
		}
		for _, s := range counts[gid] {
			out[s] = gid
		}
	}
	return out
}

func (sc *ShardController) Join(args *JoinArgs, reply *JoinReply) {
	sc.mu.Lock()
	defer sc.mu.Unlock()

	prev := sc.configs[len(sc.configs)-1]
	nextGroups := cloneGroups(prev.Groups)
	for gid, srvs := range args.Servers {
		cp := make([]string, len(srvs))
		copy(cp, srvs)
		nextGroups[gid] = cp
	}
	next := Config{
		Num:    prev.Num + 1,
		Shards: rebalance(prev.Shards, nextGroups),
		Groups: nextGroups,
	}
	sc.configs = append(sc.configs, next)
	if sc.tracer != nil {
		sc.tracer.EmitCommit("shard-ctrler", next.Num, next.Num,
			fmt.Sprintf("Config #%d after Join (%d groups)", next.Num, len(next.Groups)))
	}
}

func (sc *ShardController) Leave(args *LeaveArgs, reply *LeaveReply) {
	sc.mu.Lock()
	defer sc.mu.Unlock()

	prev := sc.configs[len(sc.configs)-1]
	nextGroups := cloneGroups(prev.Groups)
	for _, gid := range args.GIDs {
		delete(nextGroups, gid)
	}
	next := Config{
		Num:    prev.Num + 1,
		Shards: rebalance(prev.Shards, nextGroups),
		Groups: nextGroups,
	}
	sc.configs = append(sc.configs, next)
	if sc.tracer != nil {
		sc.tracer.EmitCommit("shard-ctrler", next.Num, next.Num,
			fmt.Sprintf("Config #%d after Leave (%d groups)", next.Num, len(next.Groups)))
	}
}

func (sc *ShardController) Query(args *QueryArgs, reply *QueryReply) {
	sc.mu.Lock()
	defer sc.mu.Unlock()

	idx := args.Num
	if idx < 0 || idx >= len(sc.configs) {
		idx = len(sc.configs) - 1
	}
	cfg := sc.configs[idx]
	reply.Config = Config{
		Num:    cfg.Num,
		Shards: cfg.Shards,
		Groups: cloneGroups(cfg.Groups),
	}
}
