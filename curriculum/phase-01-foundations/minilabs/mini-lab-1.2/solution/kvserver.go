package minilab

import (
	"fmt"
	"sync"
	"sync/atomic"
	"time"

	"distsys.studio/curriculum/pkg/simnet"
)

// PutAppendOp distinguishes full replacement from string concatenation.
type PutAppendOp string

const (
	OpPut    PutAppendOp = "Put"
	OpAppend PutAppendOp = "Append"
)

// GetArgs requests the current value of Key.
type GetArgs struct {
	ClientID int64
	SeqNum   uint64
	Key      string
}

func (a *GetArgs) TraceSummary() (int, string) {
	return 0, fmt.Sprintf("Get(%s) cli=%d seq=%d", a.Key, a.ClientID, a.SeqNum)
}

// GetReply returns the value for Key (empty string if missing).
type GetReply struct {
	Value string
}

// PutAppendArgs mutates Key with at-most-once semantics keyed by (ClientID, SeqNum).
type PutAppendArgs struct {
	ClientID int64
	SeqNum   uint64
	Op       PutAppendOp
	Key      string
	Value    string
}

func (a *PutAppendArgs) TraceSummary() (int, string) {
	return 0, fmt.Sprintf("%s(%s,%q) cli=%d seq=%d", a.Op, a.Key, a.Value, a.ClientID, a.SeqNum)
}

// PutAppendReply returns PrevValue (the value of Key immediately prior to an Append).
type PutAppendReply struct {
	PrevValue string
}

type clientRecord struct {
	seqNum    uint64
	prevValue string
}

// KVServer provides linearizable Get, Put, and Append with duplicate suppression.
type KVServer struct {
	mu          sync.Mutex
	nodeID      string
	tracer      *simnet.Tracer
	store       map[string]string
	lastApplied map[int64]clientRecord
}

// NewKVServer constructs a linearizable KVServer.
func NewKVServer(nodeID string, tracer *simnet.Tracer) *KVServer {
	return &KVServer{
		nodeID:      nodeID,
		tracer:      tracer,
		store:       make(map[string]string),
		lastApplied: make(map[int64]clientRecord),
	}
}

// Get reads the current value of args.Key linearly.
func (kv *KVServer) Get(args *GetArgs, reply *GetReply) {
	kv.mu.Lock()
	defer kv.mu.Unlock()
	reply.Value = kv.store[args.Key]
}

// PutAppend applies Put or Append at-most-once per (ClientID, SeqNum).
func (kv *KVServer) PutAppend(args *PutAppendArgs, reply *PutAppendReply) {
	kv.mu.Lock()
	defer kv.mu.Unlock()

	if rec, ok := kv.lastApplied[args.ClientID]; ok && args.SeqNum <= rec.seqNum {
		if args.SeqNum == rec.seqNum {
			reply.PrevValue = rec.prevValue
		}
		if kv.tracer != nil {
			kv.tracer.EmitNodeState(kv.nodeID, 0, "Deduplicated", int(args.SeqNum),
				fmt.Sprintf("dedup cli=%d seq=%d key=%s", args.ClientID, args.SeqNum, args.Key),
				map[string]any{"key": args.Key, "dedup": true})
		}
		return
	}

	prev := kv.store[args.Key]
	switch args.Op {
	case OpPut:
		kv.store[args.Key] = args.Value
	case OpAppend:
		kv.store[args.Key] = prev + args.Value
	}

	// Overwrite per-client record so table stays bounded to O(num_clients).
	kv.lastApplied[args.ClientID] = clientRecord{
		seqNum:    args.SeqNum,
		prevValue: prev,
	}
	reply.PrevValue = prev

	if kv.tracer != nil {
		kv.tracer.EmitCommit(kv.nodeID, 0, int(args.SeqNum),
			fmt.Sprintf("%s(%s)=%q", args.Op, args.Key, kv.store[args.Key]))
	}
}

// DedupTableSize returns the number of entries currently held in the deduplication map.
func (kv *KVServer) DedupTableSize() int {
	kv.mu.Lock()
	defer kv.mu.Unlock()
	return len(kv.lastApplied)
}

var nextClientID atomic.Int64

// Clerk is a client stub that retries RPCs until acknowledged by KVServer.
type Clerk struct {
	mu       sync.Mutex
	clientID int64
	seqNum   uint64
	server   *simnet.ClientEnd
}

// NewClerk creates a Clerk uniquely identified by a monotonic ClientID.
func NewClerk(server *simnet.ClientEnd) *Clerk {
	return &Clerk{
		clientID: nextClientID.Add(1),
		server:   server,
	}
}

// Get fetches key, retrying across packet drops until the server responds.
func (ck *Clerk) Get(key string) string {
	ck.mu.Lock()
	ck.seqNum++
	seq := ck.seqNum
	ck.mu.Unlock()

	args := &GetArgs{
		ClientID: ck.clientID,
		SeqNum:   seq,
		Key:      key,
	}
	for {
		var reply GetReply
		if ck.server.Call("KVServer.Get", args, &reply) {
			return reply.Value
		}
		time.Sleep(5 * time.Millisecond)
	}
}

// Put replaces key's value with val.
func (ck *Clerk) Put(key, val string) {
	_ = ck.putAppend(OpPut, key, val)
}

// Append concatenates val onto key's existing value and returns the prior value.
func (ck *Clerk) Append(key, val string) string {
	return ck.putAppend(OpAppend, key, val)
}

func (ck *Clerk) putAppend(op PutAppendOp, key, val string) string {
	ck.mu.Lock()
	ck.seqNum++
	seq := ck.seqNum
	ck.mu.Unlock()

	args := &PutAppendArgs{
		ClientID: ck.clientID,
		SeqNum:   seq,
		Op:       op,
		Key:      key,
		Value:    val,
	}
	for {
		var reply PutAppendReply
		if ck.server.Call("KVServer.PutAppend", args, &reply) {
			return reply.PrevValue
		}
		time.Sleep(5 * time.Millisecond)
	}
}
