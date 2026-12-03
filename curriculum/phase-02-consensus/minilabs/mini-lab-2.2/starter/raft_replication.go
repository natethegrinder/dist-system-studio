package minilab

import (
	"fmt"
	"math/rand"
	"sync"
	"sync/atomic"
	"time"

	"distsys.studio/curriculum/pkg/simnet"
)

// ApplyMsg delivers committed state-machine commands in strict index order.
type ApplyMsg struct {
	CommandValid bool
	Command      any
	CommandIndex int
	CommandTerm  int
}

// LogEntry stores a replicated command and the leader term when it was created.
type LogEntry struct {
	Term    int
	Command any
}

// VoteArgs implements Raft RequestVote RPC arguments.
type VoteArgs struct {
	Term         int
	CandidateID  int
	LastLogIndex int
	LastLogTerm  int
}

func (a *VoteArgs) TraceSummary() (int, string) {
	return a.Term, fmt.Sprintf("RV cand=%d t=%d last=(%d,%d)", a.CandidateID, a.Term, a.LastLogIndex, a.LastLogTerm)
}

// VoteReply implements Raft RequestVote RPC reply.
type VoteReply struct {
	Term        int
	VoteGranted bool
}

// AppendEntriesArgs mirrors Figure 2 of the Raft paper.
type AppendEntriesArgs struct {
	Term         int
	LeaderID     int
	PrevLogIndex int
	PrevLogTerm  int
	Entries      []LogEntry
	LeaderCommit int
}

func (a *AppendEntriesArgs) TraceSummary() (int, string) {
	return a.Term, fmt.Sprintf("AE ldr=%d t=%d prev=(%d,%d) n=%d cmt=%d",
		a.LeaderID, a.Term, a.PrevLogIndex, a.PrevLogTerm, len(a.Entries), a.LeaderCommit)
}

// AppendEntriesReply includes conflict hint fields for fast log backtracking.
type AppendEntriesReply struct {
	Term          int
	Success       bool
	ConflictIndex int
	ConflictTerm  int
}

func (r *AppendEntriesReply) TraceSummary() (int, string) {
	return r.Term, fmt.Sprintf("AE reply t=%d ok=%v conflictIdx=%d", r.Term, r.Success, r.ConflictIndex)
}

// RaftNode implements leader election + full AppendEntries log replication.
type RaftNode struct {
	mu        sync.Mutex
	applyCond *sync.Cond
	peers     []*simnet.ClientEnd
	me        int
	nodeID    string
	tracer    *simnet.Tracer
	applyCh   chan ApplyMsg
	dead      atomic.Bool
	rng       *rand.Rand

	currentTerm int
	votedFor    int
	role        string
	log         []LogEntry

	commitIndex int
	lastApplied int
	nextIndex   []int
	matchIndex  []int

	lastReset       time.Time
	electionTimeout time.Duration
}

// NewRaftNode constructs a RaftNode and launches its ticker and applier goroutines.
func NewRaftNode(me int, peers []*simnet.ClientEnd, applyCh chan ApplyMsg, tracer *simnet.Tracer) *RaftNode {
	rf := &RaftNode{
		peers:       peers,
		me:          me,
		nodeID:      fmt.Sprintf("n%d", me),
		tracer:      tracer,
		applyCh:     applyCh,
		rng:         rand.New(rand.NewSource(time.Now().UnixNano() + int64(me)*7919)),
		currentTerm: 0,
		votedFor:    -1,
		role:        "Follower",
		log:         []LogEntry{{Term: 0}},
		nextIndex:   make([]int, len(peers)),
		matchIndex:  make([]int, len(peers)),
	}
	rf.applyCond = sync.NewCond(&rf.mu)
	rf.resetTimerLocked()
	go rf.ticker()
	go rf.applier()
	return rf
}

// SeedStateForTest initializes term, role, and log entries before tests inspect Figure-8 cases.
func (rf *RaftNode) SeedStateForTest(term int, role string, entries []LogEntry) {
	rf.mu.Lock()
	defer rf.mu.Unlock()
	rf.currentTerm = term
	rf.role = role
	rf.votedFor = -1
	rf.log = make([]LogEntry, len(entries))
	copy(rf.log, entries)
	for i := range rf.peers {
		rf.nextIndex[i] = len(rf.log)
		rf.matchIndex[i] = 0
	}
	rf.matchIndex[rf.me] = len(rf.log) - 1
	rf.resetTimerLocked()
}

// GetState returns (currentTerm, isLeader).
func (rf *RaftNode) GetState() (int, bool) {
	rf.mu.Lock()
	defer rf.mu.Unlock()
	return rf.currentTerm, rf.role == "Leader" && !rf.dead.Load()
}

// CommitIndex returns the node's current commitIndex safely.
func (rf *RaftNode) CommitIndex() int {
	rf.mu.Lock()
	defer rf.mu.Unlock()
	return rf.commitIndex
}

// Start appends command to the leader's log and triggers immediate replication.
//
// LAB EXERCISE:
//  1. Return (-1, currentTerm, false) if rf.role != "Leader".
//  2. Append LogEntry{Term: currentTerm, Command: command} to rf.log.
//  3. Update matchIndex[rf.me] and trigger replicateAll().
func (rf *RaftNode) Start(command any) (int, int, bool) {
	rf.mu.Lock()
	defer rf.mu.Unlock()
	return -1, rf.currentTerm, false
}

// Kill terminates background loops on this node.
func (rf *RaftNode) Kill() {
	rf.dead.Store(true)
	rf.mu.Lock()
	rf.applyCond.Broadcast()
	rf.mu.Unlock()
}

func (rf *RaftNode) resetTimerLocked() {
	rf.lastReset = time.Now()
	rf.electionTimeout = time.Duration(165+rf.rng.Intn(155)) * time.Millisecond
}

func (rf *RaftNode) lastLogInfoLocked() (int, int) {
	idx := len(rf.log) - 1
	return idx, rf.log[idx].Term
}

func (rf *RaftNode) stepDownLocked(newTerm int) {
	rf.currentTerm = newTerm
	rf.role = "Follower"
	rf.votedFor = -1
}

// RequestVote is pre-wired from Mini-Lab 2.1 so you can focus on AppendEntries replication!
func (rf *RaftNode) RequestVote(args *VoteArgs, reply *VoteReply) {
	rf.mu.Lock()
	defer rf.mu.Unlock()

	if args.Term < rf.currentTerm {
		reply.Term = rf.currentTerm
		reply.VoteGranted = false
		return
	}
	if args.Term > rf.currentTerm {
		rf.stepDownLocked(args.Term)
	}
	reply.Term = rf.currentTerm

	lastIdx, lastTerm := rf.lastLogInfoLocked()
	upToDate := args.LastLogTerm > lastTerm || (args.LastLogTerm == lastTerm && args.LastLogIndex >= lastIdx)
	if (rf.votedFor == -1 || rf.votedFor == args.CandidateID) && upToDate {
		rf.votedFor = args.CandidateID
		rf.resetTimerLocked()
		reply.VoteGranted = true
		return
	}
	reply.VoteGranted = false
}

// AppendEntries validates PrevLogIndex/PrevLogTerm, merges entries, and updates commitIndex.
//
// LAB EXERCISE:
//  1. Reject stale terms (args.Term < rf.currentTerm).
//  2. Step down to Follower & reset election timer for valid leader RPCs.
//  3. Check log consistency at args.PrevLogIndex / args.PrevLogTerm; populate ConflictIndex/ConflictTerm on mismatch.
//  4. Merge args.Entries without truncating matching entries if an older RPC arrives out of order.
//  5. Advance commitIndex = min(args.LeaderCommit, len(rf.log)-1) and call rf.applyCond.Signal().
func (rf *RaftNode) AppendEntries(args *AppendEntriesArgs, reply *AppendEntriesReply) {
	rf.mu.Lock()
	defer rf.mu.Unlock()
	reply.Term = rf.currentTerm
	reply.Success = false
}

// replicateAll sends AppendEntries from nextIndex[peer] to every follower and
// advances commitIndex when a current-term entry reaches a majority (§5.4.2 Figure 8).
func (rf *RaftNode) replicateAll() {
	// LAB EXERCISE: Implement parallel AppendEntries replication, conflict backtracking,
	// and Figure-8 safe commitIndex advancement!
}

func (rf *RaftNode) startElection() {
	rf.mu.Lock()
	rf.role = "Candidate"
	rf.currentTerm++
	rf.votedFor = rf.me
	rf.resetTimerLocked()
	termStarted := rf.currentTerm
	lastIdx, lastTerm := rf.lastLogInfoLocked()
	rf.mu.Unlock()

	votes := 1
	quorum := len(rf.peers)/2 + 1

	for i := range rf.peers {
		if i == rf.me {
			continue
		}
		go func(peer int) {
			args := &VoteArgs{
				Term:         termStarted,
				CandidateID:  rf.me,
				LastLogIndex: lastIdx,
				LastLogTerm:  lastTerm,
			}
			var reply VoteReply
			if !rf.peers[peer].Call("RaftNode.RequestVote", args, &reply) {
				return
			}

			rf.mu.Lock()
			defer rf.mu.Unlock()
			if reply.Term > rf.currentTerm {
				rf.stepDownLocked(reply.Term)
				rf.resetTimerLocked()
				return
			}
			if rf.role != "Candidate" || rf.currentTerm != termStarted {
				return
			}
			if reply.VoteGranted {
				votes++
				if votes >= quorum && rf.role == "Candidate" {
					rf.role = "Leader"
					for p := range rf.peers {
						rf.nextIndex[p] = len(rf.log)
						rf.matchIndex[p] = 0
					}
					rf.matchIndex[rf.me] = len(rf.log) - 1
					go rf.replicateAll()
				}
			}
		}(i)
	}
}

func (rf *RaftNode) applier() {
	for !rf.dead.Load() {
		rf.mu.Lock()
		for !rf.dead.Load() && rf.lastApplied >= rf.commitIndex {
			rf.applyCond.Wait()
		}
		if rf.dead.Load() {
			rf.mu.Unlock()
			return
		}
		var pending []ApplyMsg
		for rf.lastApplied < rf.commitIndex {
			rf.lastApplied++
			entry := rf.log[rf.lastApplied]
			pending = append(pending, ApplyMsg{
				CommandValid: true,
				Command:      entry.Command,
				CommandIndex: rf.lastApplied,
				CommandTerm:  entry.Term,
			})
		}
		rf.mu.Unlock()

		for _, msg := range pending {
			if rf.dead.Load() {
				return
			}
			if rf.applyCh != nil {
				rf.applyCh <- msg
			}
		}
	}
}

func (rf *RaftNode) ticker() {
	lastRep := time.Time{}
	for !rf.dead.Load() {
		time.Sleep(15 * time.Millisecond)

		rf.mu.Lock()
		role := rf.role
		timedOut := role != "Leader" && time.Since(rf.lastReset) >= rf.electionTimeout
		dueRep := role == "Leader" && time.Since(lastRep) >= 45*time.Millisecond
		rf.mu.Unlock()

		if timedOut {
			rf.startElection()
		} else if dueRep {
			lastRep = time.Now()
			rf.replicateAll()
		}
	}
}
