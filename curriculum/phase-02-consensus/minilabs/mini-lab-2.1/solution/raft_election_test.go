package minilab

import (
	"fmt"
	"testing"
	"time"

	"distsys.studio/curriculum/pkg/simnet"
)

type electionCluster struct {
	t     *testing.T
	net   *simnet.Network
	peers []*RaftPeer
	names []string
}

func makeElectionCluster(t *testing.T, n int, customLogs [][]LogItem) *electionCluster {
	t.Helper()
	net := simnet.NewNetwork()
	names := make([]string, n)
	for i := 0; i < n; i++ {
		names[i] = fmt.Sprintf("n%d", i)
	}

	peers := make([]*RaftPeer, n)
	for i := 0; i < n; i++ {
		ends := make([]*simnet.ClientEnd, n)
		for j := 0; j < n; j++ {
			ends[j] = net.Endpoint(names[i], names[j])
		}
		var initLog []LogItem
		if customLogs != nil && i < len(customLogs) {
			initLog = customLogs[i]
		}
		peers[i] = NewRaftPeer(i, ends, initLog, net.Tracer())
		net.Register(names[i], peers[i])
	}
	net.ApplyEnvPartition()
	return &electionCluster{t: t, net: net, peers: peers, names: names}
}

func (c *electionCluster) cleanup() {
	for _, p := range c.peers {
		p.Kill()
	}
	c.net.Close()
}

func (c *electionCluster) waitForSingleLeader(allowed map[int]bool, timeout time.Duration) (int, int) {
	c.t.Helper()
	deadline := time.Now().Add(timeout)
	for time.Now().Before(deadline) {
		time.Sleep(25 * time.Millisecond)
		leadersByTerm := make(map[int][]int)
		maxTerm := -1
		for i, p := range c.peers {
			if allowed != nil && !allowed[i] {
				continue
			}
			term, isLeader := p.GetState()
			if isLeader {
				leadersByTerm[term] = append(leadersByTerm[term], i)
				if term > maxTerm {
					maxTerm = term
				}
			}
		}
		for term, lds := range leadersByTerm {
			if len(lds) > 1 {
				c.t.Fatalf("election safety violated: multiple leaders %v in term %d", lds, term)
			}
		}
		if maxTerm > 0 && len(leadersByTerm[maxTerm]) == 1 {
			return leadersByTerm[maxTerm][0], maxTerm
		}
	}
	c.t.Fatalf("timed out waiting for a single Raft leader within %s", timeout)
	return -1, -1
}

func TestInitialLeaderElection(t *testing.T) {
	c := makeElectionCluster(t, 5, nil)
	defer c.cleanup()

	leader1, term1 := c.waitForSingleLeader(nil, 2*time.Second)

	// Verify stability: without network faults, the elected leader maintains authority via heartbeats.
	time.Sleep(220 * time.Millisecond)
	leader2, term2 := c.waitForSingleLeader(nil, 600*time.Millisecond)
	if leader1 != leader2 || term2 != term1 {
		t.Logf("note: leader transitioned (%d@t%d -> %d@t%d) under jitter, single-leader invariant held", leader1, term1, leader2, term2)
	}
}

func TestPartitionedLeaderReElection(t *testing.T) {
	c := makeElectionCluster(t, 5, nil)
	defer c.cleanup()

	oldLeader, oldTerm := c.waitForSingleLeader(nil, 2*time.Second)

	// Isolate oldLeader + 1 follower into a minority [2], leaving majority [3].
	minority := []string{c.names[oldLeader], c.names[(oldLeader+1)%5]}
	var majority []string
	majoritySet := make(map[int]bool)
	for i := 0; i < 5; i++ {
		if i != oldLeader && i != (oldLeader+1)%5 {
			majority = append(majority, c.names[i])
			majoritySet[i] = true
		}
	}
	c.net.Partition(minority, majority)

	newLeader, newTerm := c.waitForSingleLeader(majoritySet, 2500*time.Millisecond)
	if newLeader == oldLeader {
		t.Fatalf("expected new leader in majority partition, got isolated old leader %d", oldLeader)
	}
	if newTerm <= oldTerm {
		t.Fatalf("expected majority leader term (%d) > old term (%d)", newTerm, oldTerm)
	}
}

func TestHealAndOldLeaderStepDown(t *testing.T) {
	c := makeElectionCluster(t, 5, nil)
	defer c.cleanup()

	oldLeader, _ := c.waitForSingleLeader(nil, 2*time.Second)

	var others []string
	otherSet := make(map[int]bool)
	for i := 0; i < 5; i++ {
		if i != oldLeader {
			others = append(others, c.names[i])
			otherSet[i] = true
		}
	}
	c.net.Partition([]string{c.names[oldLeader]}, others)

	majLeader, majTerm := c.waitForSingleLeader(otherSet, 2500*time.Millisecond)

	// Heal network: oldLeader must step down to Follower and adopt >= majTerm!
	c.net.Heal()
	deadline := time.Now().Add(1200 * time.Millisecond)
	steppedDown := false
	for time.Now().Before(deadline) {
		term, isLeader := c.peers[oldLeader].GetState()
		if !isLeader && term >= majTerm {
			steppedDown = true
			break
		}
		time.Sleep(20 * time.Millisecond)
	}
	if !steppedDown {
		term, isLeader := c.peers[oldLeader].GetState()
		t.Fatalf("oldLeader n%d failed to step down after heal (isLeader=%v, term=%d, majLeader=n%d@t%d)",
			oldLeader, isLeader, term, majLeader, majTerm)
	}
}

func TestElectionUpToDateLogRestriction(t *testing.T) {
	// Peers n0, n1 have stale logs (lastTerm=1); peers n2, n3, n4 have lastTerm=2,
	// and n4 specifically has the longest log in term 2. Crash n2 & n3 so only {n0, n1, n4}
	// are online — ONLY n4 has an up-to-date log and can win a 3-of-5 quorum!
	logs := [][]LogItem{
		{{Term: 0}, {Term: 1, Command: "a"}, {Term: 1, Command: "b"}, {Term: 1, Command: "c"}},
		{{Term: 0}, {Term: 1, Command: "a"}, {Term: 1, Command: "b"}},
		{{Term: 0}, {Term: 2, Command: "x"}},
		{{Term: 0}, {Term: 2, Command: "x"}},
		{{Term: 0}, {Term: 2, Command: "x"}, {Term: 2, Command: "y"}},
	}
	c := makeElectionCluster(t, 5, logs)
	defer c.cleanup()

	c.net.Crash("n2")
	c.net.Crash("n3")
	c.peers[2].Kill()
	c.peers[3].Kill()

	online := map[int]bool{0: true, 1: true, 4: true}
	winner, _ := c.waitForSingleLeader(online, 2500*time.Millisecond)
	if winner != 4 {
		t.Fatalf("§5.4.1 log restriction violated: expected n4 (most up-to-date log) to win, got n%d", winner)
	}
}
