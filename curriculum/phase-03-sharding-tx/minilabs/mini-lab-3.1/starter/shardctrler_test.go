package minilab

import (
	"testing"

	"distsys.studio/curriculum/pkg/simnet"
)

func TestShardJoinAndEvenBalance(t *testing.T) {
	net := simnet.NewNetwork()
	defer net.Close()

	sc := NewShardController(net.Tracer())
	net.Register("ctrler", sc)
	cli := net.Endpoint("admin", "ctrler")

	cli.Call("ShardController.Join", &JoinArgs{
		Servers: map[int][]string{101: {"g1-a"}, 102: {"g2-a"}, 103: {"g3-a"}},
	}, &JoinReply{})

	var q QueryReply
	cli.Call("ShardController.Query", &QueryArgs{Num: -1}, &q)
	if q.Config.Num != 1 {
		t.Fatalf("expected Config.Num=1, got %d", q.Config.Num)
	}

	counts := map[int]int{}
	for _, gid := range q.Config.Shards {
		if gid == 0 {
			t.Fatalf("unassigned shard in %v", q.Config.Shards)
		}
		counts[gid]++
	}
	for _, gid := range []int{101, 102, 103} {
		if counts[gid] < 3 || counts[gid] > 4 {
			t.Fatalf("unbalanced shard distribution: %v", counts)
		}
	}
}

func TestShardMinimalMovementOnLeave(t *testing.T) {
	net := simnet.NewNetwork()
	defer net.Close()

	sc := NewShardController(net.Tracer())
	net.Register("ctrler", sc)
	cli := net.Endpoint("admin", "ctrler")

	cli.Call("ShardController.Join", &JoinArgs{
		Servers: map[int][]string{101: {"a"}, 102: {"b"}, 103: {"c"}},
	}, &JoinReply{})
	var before QueryReply
	cli.Call("ShardController.Query", &QueryArgs{Num: -1}, &before)

	cli.Call("ShardController.Leave", &LeaveArgs{GIDs: []int{102}}, &LeaveReply{})
	var after QueryReply
	cli.Call("ShardController.Query", &QueryArgs{Num: -1}, &after)

	movedFromSurvivors := 0
	for s := 0; s < NShards; s++ {
		if after.Config.Shards[s] == 102 || after.Config.Shards[s] == 0 {
			t.Fatalf("shard %d still points to removed/invalid group: %v", s, after.Config.Shards)
		}
		if before.Config.Shards[s] != 102 && after.Config.Shards[s] != before.Config.Shards[s] {
			movedFromSurvivors++
		}
	}
	if movedFromSurvivors > 1 {
		t.Fatalf("expected minimal shard movement from surviving groups, moved=%d", movedFromSurvivors)
	}
}
