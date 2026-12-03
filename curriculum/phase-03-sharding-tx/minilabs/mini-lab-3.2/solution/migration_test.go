package minilab

import (
	"testing"

	"distsys.studio/curriculum/pkg/simnet"
)

func TestRejectWrongGroupDuringMigration(t *testing.T) {
	net := simnet.NewNetwork()
	defer net.Close()

	g1 := NewReplicaGroup("gid-101", 101, []int{0, 1}, net.Tracer())
	g2 := NewReplicaGroup("gid-102", 102, []int{}, net.Tracer())
	net.Register("g1", g1)
	net.Register("g2", g2)

	c1 := net.Endpoint("client", "g1")
	var wrep ShardWriteReply
	c1.Call("ReplicaGroup.Write", &ShardWriteArgs{Shard: 0, Key: "prompt", Value: "tok1", ClientID: 7, SeqNum: 1}, &wrep)
	if wrep.Err != OK {
		t.Fatalf("expected initial write OK, got %s", wrep.Err)
	}

	// Reconfigure shard 0 from g1 (101) -> g2 (102).
	newOwners := map[int]int{0: 102, 1: 101}
	g1.BeginReconfig(2, newOwners)
	g2.BeginReconfig(2, newOwners)

	// Both g1 (Frozen) and g2 (still Pulling) must reject writes until handoff completes!
	c1.Call("ReplicaGroup.Write", &ShardWriteArgs{Shard: 0, Key: "prompt", Value: "+stale", ClientID: 7, SeqNum: 2}, &wrep)
	if wrep.Err != ErrWrongGroup {
		t.Fatalf("expected fenced outgoing group g1 to return ErrWrongGroup, got %s", wrep.Err)
	}

	c2 := net.Endpoint("client", "g2")
	c2.Call("ReplicaGroup.Write", &ShardWriteArgs{Shard: 0, Key: "prompt", Value: "+early", ClientID: 7, SeqNum: 2}, &wrep)
	if wrep.Err != ErrWrongGroup {
		t.Fatalf("expected Pulling group g2 to return ErrWrongGroup before PullShard, got %s", wrep.Err)
	}
}

func TestAtomicShardAndDedupPull(t *testing.T) {
	net := simnet.NewNetwork()
	defer net.Close()

	g1 := NewReplicaGroup("gid-101", 101, []int{0}, net.Tracer())
	g2 := NewReplicaGroup("gid-102", 102, []int{}, net.Tracer())
	net.Register("g1", g1)
	net.Register("g2", g2)

	c1 := net.Endpoint("client", "g1")
	var wrep ShardWriteReply
	c1.Call("ReplicaGroup.Write", &ShardWriteArgs{Shard: 0, Key: "kv", Value: "blockA", ClientID: 42, SeqNum: 1}, &wrep)

	owners := map[int]int{0: 102}
	g1.BeginReconfig(2, owners)
	g2.BeginReconfig(2, owners)

	if !g2.InstallPulledShard(net.Endpoint("g2", "g1"), 2, 0) {
		t.Fatalf("expected InstallPulledShard to succeed")
	}

	// Replay duplicate (ClientID=42, SeqNum=1) against NEW owner g2: must NOT double-append!
	c2 := net.Endpoint("client", "g2")
	c2.Call("ReplicaGroup.Write", &ShardWriteArgs{Shard: 0, Key: "kv", Value: "blockA", ClientID: 42, SeqNum: 1}, &wrep)
	if wrep.Err != OK {
		t.Fatalf("expected deduplicated replay on g2 to return OK, got %s", wrep.Err)
	}

	// New SeqNum=2 succeeds cleanly on g2.
	c2.Call("ReplicaGroup.Write", &ShardWriteArgs{Shard: 0, Key: "kv", Value: "+blockB", ClientID: 42, SeqNum: 2}, &wrep)
	val, errStr := g2.ReadKey(0, "kv")
	if errStr != OK || val != "blockA+blockB" {
		t.Fatalf("expected migrated value 'blockA+blockB', got %q (err=%s)", val, errStr)
	}
}
