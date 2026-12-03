package minilab

import (
	"fmt"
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
	ShardFrozen   ShardPhase = "Frozen" // Outgoing shard fenced against writes, ready for PullShard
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

// ReplicaGroup models a shard-serving group executing live reconfiguration.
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

// BeginReconfig transitions outgoing shards to ShardFrozen and incoming shards to ShardPulling.
func (rg *ReplicaGroup) BeginReconfig(newConfigNum int, newOwnerByShard map[int]int) {
	rg.mu.Lock()
	defer rg.mu.Unlock()
	rg.configNum = newConfigNum
	for s, ownerGID := range newOwnerByShard {
		cur := rg.states[s]
		if ownerGID == rg.gid {
			if cur != ShardServing {
				rg.states[s] = ShardPulling
			}
		} else {
			if cur == ShardServing {
				rg.states[s] = ShardFrozen
			} else if cur != ShardFrozen {
				rg.states[s] = ShardNotOwned
			}
		}
	}
}

func (rg *ReplicaGroup) Write(args *ShardWriteArgs, reply *ShardWriteReply) {
	rg.mu.Lock()
	defer rg.mu.Unlock()

	if rg.states[args.Shard] != ShardServing {
		reply.Err = ErrWrongGroup
		return
	}
	if prevSeq, ok := rg.lastSeq[args.ClientID]; ok && args.SeqNum <= prevSeq {
		reply.Err = OK
		return
	}
	if rg.data[args.Shard] == nil {
		rg.data[args.Shard] = make(map[string]string)
	}
	rg.data[args.Shard][args.Key] += args.Value
	rg.lastSeq[args.ClientID] = args.SeqNum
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

	if args.ConfigNum > rg.configNum {
		reply.Err = ErrNotReady
		return
	}
	cpData := make(map[string]string)
	for k, v := range rg.data[args.Shard] {
		cpData[k] = v
	}
	cpSeq := make(map[int64]uint64, len(rg.lastSeq))
	for cid, seq := range rg.lastSeq {
		cpSeq[cid] = seq
	}
	reply.Data = cpData
	reply.LastSeq = cpSeq
	reply.Err = OK
}

func (rg *ReplicaGroup) InstallPulledShard(src *simnet.ClientEnd, configNum int, shard int) bool {
	var rep PullShardReply
	if !src.Call("ReplicaGroup.PullShard", &PullShardArgs{ConfigNum: configNum, Shard: shard}, &rep) || rep.Err != OK {
		return false
	}

	rg.mu.Lock()
	defer rg.mu.Unlock()
	if rg.states[shard] != ShardPulling {
		return true
	}
	cpData := make(map[string]string, len(rep.Data))
	for k, v := range rep.Data {
		cpData[k] = v
	}
	rg.data[shard] = cpData
	for cid, seq := range rep.LastSeq {
		if seq > rg.lastSeq[cid] {
			rg.lastSeq[cid] = seq
		}
	}
	rg.states[shard] = ShardServing
	if rg.tracer != nil {
		rg.tracer.EmitCommit(rg.name, configNum, shard,
			fmt.Sprintf("%s installed shard %d at cfg#%d", rg.name, shard, configNum))
	}
	return true
}
