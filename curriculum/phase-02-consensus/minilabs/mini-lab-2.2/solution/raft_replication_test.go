package minilab

import (
	"fmt"
	"sync"
	"testing"
	"time"

	"distsys.studio/curriculum/pkg/simnet"
)

type replHarness struct {
	t         *testing.T
	net       *simnet.Network
	nodes     []*RaftNode
	names     []string
	mu        sync.Mutex
	committed map[int]map[int]any // node -> index -> command
}

func makeReplHarness(t *testing.T, n int) *replHarness {
	t.Helper()
	net := simnet.NewNetwork()
	h := &replHarness{
		t:         t,
		net:       net,
		nodes:     make([]*RaftNode, n),
		names:     make([]string, n),
		committed: make(map[int]map[int]any),
	}
	for i := 0; i < n; i++ {
		h.names[i] = fmt.Sprintf("n%d", i)
		h.committed[i] = make(map[int]any)
	}
	for i := 0; i < n; i++ {
		ends := make([]*simnet.ClientEnd, n)
		for j := 0; j < n; j++ {
			ends[j] = net.Endpoint(h.names[i], h.names[j])
		}
		applyCh := make(chan ApplyMsg, 256)
		idx := i
		h.nodes[i] = NewRaftNode(i, ends, applyCh, net.Tracer())
		net.Register(h.names[i], h.nodes[i])
		go func() {
			for msg := range applyCh {
				if !msg.CommandValid {
					continue
				}
				h.mu.Lock()
				for peer, peerMap := range h.committed {
					if prev, ok := peerMap[msg.CommandIndex]; ok && prev != msg.Command {
						t.Errorf("log safety violation at index %d: n%d applied %v vs n%d applied %v",
							msg.CommandIndex, idx, msg.Command, peer, prev)
					}
				}
				h.committed[idx][msg.CommandIndex] = msg.Command
				h.mu.Unlock()
			}
		}()
	}
	net.ApplyEnvPartition()
	return h
}

func (h *replHarness) cleanup() {
	for _, rf := range h.nodes {
		rf.Kill()
	}
	h.net.Close()
}

func (h *replHarness) nCommitted(index int) (int, any) {
	h.mu.Lock()
	defer h.mu.Unlock()
	cnt := 0
	var cmd any
	for i := range h.nodes {
		if v, ok := h.committed[i][index]; ok {
			cnt++
			cmd = v
		}
	}
	return cnt, cmd
}

func (h *replHarness) proposeAndCommit(cmd any, expectedServers int, timeout time.Duration) int {
	h.t.Helper()
	deadline := time.Now().Add(timeout)
	for time.Now().Before(deadline) {
		idx := -1
		for _, rf := range h.nodes {
			if i, _, ok := rf.Start(cmd); ok {
				idx = i
				break
			}
		}
		if idx != -1 {
			waitEnd := time.Now().Add(900 * time.Millisecond)
			for time.Now().Before(waitEnd) {
				nd, got := h.nCommitted(idx)
				if nd >= expectedServers && got == cmd {
					return idx
				}
				time.Sleep(20 * time.Millisecond)
			}
		} else {
			time.Sleep(35 * time.Millisecond)
		}
	}
	h.t.Fatalf("failed to reach agreement on command %v across %d servers within %s", cmd, expectedServers, timeout)
	return -1
}

func TestBasicLogReplication(t *testing.T) {
	h := makeReplHarness(t, 3)
	defer h.cleanup()

	for step := 1; step <= 5; step++ {
		cmd := fmt.Sprintf("put:k%d=v%d", step, step*10)
		gotIdx := h.proposeAndCommit(cmd, 3, 3*time.Second)
		if gotIdx != step {
			t.Fatalf("expected sequential log index %d, got %d", step, gotIdx)
		}
	}
}

func TestFollowerConflictBacktracking(t *testing.T) {
	h := makeReplHarness(t, 5)
	defer h.cleanup()

	h.proposeAndCommit("entry-1", 5, 3*time.Second)

	// Crash two followers so they miss entries, and seed divergent uncommitted entries on n4!
	h.net.Crash("n3")
	h.net.Crash("n4")

	h.proposeAndCommit("entry-2", 3, 3*time.Second)
	h.proposeAndCommit("entry-3", 3, 3*time.Second)

	// Inject divergent uncommitted entries at indices 2..4 on n4 with stale term 1.
	h.nodes[4].SeedStateForTest(1, "Follower", []LogEntry{
		{Term: 0},
		{Term: 1, Command: "entry-1"},
		{Term: 1, Command: "divergent-a"},
		{Term: 1, Command: "divergent-b"},
		{Term: 1, Command: "divergent-c"},
	})

	h.net.Recover("n3")
	h.net.Recover("n4")

	// Propose entry-4 and require ALL 5 peers (including repaired n3 and n4) to commit!
	h.proposeAndCommit("entry-4", 5, 4*time.Second)
}

func TestReplicationUnderPacketLoss(t *testing.T) {
	h := makeReplHarness(t, 5)
	defer h.cleanup()
	h.net.SetDropRate(0.20, 0.15)

	for i := 1; i <= 10; i++ {
		if i == 4 {
			h.net.Crash("n2")
		}
		if i == 7 {
			h.net.Recover("n2")
		}
		quorum := 4
		if i < 4 || i >= 7 {
			quorum = 4
		}
		h.proposeAndCommit(fmt.Sprintf("lossy-cmd-%d", i), quorum, 5*time.Second)
	}
}

func TestFigure8CurrentTermCommitSafety(t *testing.T) {
	h := makeReplHarness(t, 5)
	defer h.cleanup()

	// Pause automatic elections on followers by setting high term 4 on leader n0,
	// while entry at index 1 has OLD term 2!
	priorTermLog := []LogEntry{{Term: 0}, {Term: 2, Command: "old-term-entry"}}
	h.nodes[0].SeedStateForTest(4, "Leader", priorTermLog)
	for i := 1; i < 5; i++ {
		h.nodes[i].SeedStateForTest(4, "Follower", []LogEntry{{Term: 0}})
	}

	// Replicate the term-2 entry across all 5 nodes while leader is in term 4.
	h.nodes[0].replicateAll()
	time.Sleep(180 * time.Millisecond)

	// Figure 8 rule: even though all 5 replicas now hold index 1 (term 2),
	// leader in term 4 MUST NOT advance commitIndex until an entry from term 4 is replicated!
	if ci := h.nodes[0].CommitIndex(); ci != 0 {
		t.Fatalf("§5.4.2 Figure-8 safety violated: leader committed prior-term entry (commitIndex=%d) without a current-term entry!", ci)
	}

	// Now propose a current-term (term 4) entry: BOTH index 1 and index 2 must commit!
	idx := h.proposeAndCommit("current-term-anchor", 5, 3*time.Second)
	if idx != 2 {
		t.Fatalf("expected anchor at index 2, got %d", idx)
	}
	n1, cmd1 := h.nCommitted(1)
	if n1 < 5 || cmd1 != "old-term-entry" {
		t.Fatalf("expected old-term-entry at index 1 to commit alongside term-4 anchor, got count=%d cmd=%v", n1, cmd1)
	}
}
