package minilab

import (
	"sync"

	"distsys.studio/curriculum/pkg/simnet"
)

const (
	OK            = "OK"
	ErrWrongGroup = "ErrWrongGroup"
	ErrNotReady   = "ErrNotReady"
)

type ShardPhase string

const (
	ShardNotOwned ShardPhase = "NotOwned"
	ShardServing  ShardPhase = "Serving"
	ShardPulling  ShardPhase = "Pulling"
	ShardFrozen   ShardPhase = "Frozen"
)

type ShardWriteArgs struct {
	Shard    int
	Key      string
	Value    string
	ClientID int64
	SeqNum   uint64
}

type ShardWriteReply struct {
	Err string
}

type PullShardArgs struct {
	ConfigNum int
	Shard     int
}

type PullShardReply struct {
	Err     string
	Data    map[string]string
	LastSeq map[int64]uint64
}

type ReplicaGroup struct {
	mu        sync.Mutex
	name      string
	gid       int
	tracer    *simnet.Tracer
	configNum int
	states    map[int]ShardPhase
	data      map[int]map[string]string
	lastSeq   map[int64]uint64
}

func NewReplicaGroup(name string, gid int, initialOwned []int, tracer *simnet.Tracer) *ReplicaGroup {
	rg := &ReplicaGroup{
		name:      name,
		gid:       gid,
		tracer:    tracer,
		configNum: 1,
		states:    make(map[int]ShardPhase),
		data:      make(map[int]map[string]string),
		lastSeq:   make(map[int64]uint64),
	}
	for _, s := range initialOwned {
		rg.states[s] = ShardServing
		rg.data[s] = make(map[string]string)
	}
	return rg
}

// LAB EXERCISE: Fence outgoing shards (ShardFrozen) and mark newly acquired shards ShardPulling.
func (rg *ReplicaGroup) BeginReconfig(newConfigNum int, newOwnerByShard map[int]int) {
	rg.mu.Lock()
	defer rg.mu.Unlock()
	rg.configNum = newConfigNum
}

// LAB EXERCISE: Reject writes unless shard is ShardServing, and deduplicate by (ClientID, SeqNum).
func (rg *ReplicaGroup) Write(args *ShardWriteArgs, reply *ShardWriteReply) {
	rg.mu.Lock()
	defer rg.mu.Unlock()
	if rg.data[args.Shard] == nil {
		rg.data[args.Shard] = make(map[string]string)
	}
	rg.data[args.Shard][args.Key] += args.Value
	reply.Err = OK
}

func (rg *ReplicaGroup) ReadKey(shard int, key string) (string, string) {
	rg.mu.Lock()
	defer rg.mu.Unlock()
	if rg.states[shard] != ShardServing {
		return "", ErrWrongGroup
	}
	return rg.data[shard][key], OK
}

func (rg *ReplicaGroup) PullShard(args *PullShardArgs, reply *PullShardReply) {
	rg.mu.Lock()
	defer rg.mu.Unlock()
	reply.Err = ErrNotReady
}

// LAB EXERCISE: Pull Data + LastSeq from source group and transition ShardPulling -> ShardServing.
func (rg *ReplicaGroup) InstallPulledShard(src *simnet.ClientEnd, configNum int, shard int) bool {
	return false
}
