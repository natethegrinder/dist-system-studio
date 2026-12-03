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
	role        string // "Follower" | "Candidate" | "Leader"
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
// Returns (index, term, isLeader).
func (rf *RaftNode) Start(command any) (int, int, bool) {
	rf.mu.Lock()
	if rf.role != "Leader" || rf.dead.Load() {
		term := rf.currentTerm
		rf.mu.Unlock()
		return -1, term, false
	}
	idx := len(rf.log)
	term := rf.currentTerm
	rf.log = append(rf.log, LogEntry{Term: term, Command: command})
	rf.matchIndex[rf.me] = idx
	rf.nextIndex[rf.me] = idx + 1
	if rf.tracer != nil {
		rf.tracer.EmitNodeState(rf.nodeID, term, "Leader", rf.commitIndex,
			fmt.Sprintf("Start idx=%d cmd=%v", idx, command),
			map[string]any{"log_len": len(rf.log)})
	}
	rf.mu.Unlock()

	rf.replicateAll()
	return idx, term, true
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

// RequestVote processes candidate vote requests (§5.2 & §5.4.1).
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

// AppendEntries validates PrevLogIndex/PrevLogTerm, reconciles entries without
// truncating valid longer suffixes on stale RPCs, and advances commitIndex.
func (rf *RaftNode) AppendEntries(args *AppendEntriesArgs, reply *AppendEntriesReply) {
	rf.mu.Lock()
	defer rf.mu.Unlock()

	if args.Term < rf.currentTerm {
		reply.Term = rf.currentTerm
		reply.Success = false
		return
	}

	if args.Term > rf.currentTerm {
		rf.stepDownLocked(args.Term)
	} else if rf.role != "Follower" {
		rf.role = "Follower"
	}
	rf.resetTimerLocked()
	reply.Term = rf.currentTerm

	if args.PrevLogIndex >= len(rf.log) {
		reply.Success = false
		reply.ConflictIndex = len(rf.log)
		reply.ConflictTerm = -1
		return
	}

	if rf.log[args.PrevLogIndex].Term != args.PrevLogTerm {
		reply.Success = false
		conflictTerm := rf.log[args.PrevLogIndex].Term
		reply.ConflictTerm = conflictTerm
		firstIdx := args.PrevLogIndex
		for firstIdx > 1 && rf.log[firstIdx-1].Term == conflictTerm {
			firstIdx--
		}
		reply.ConflictIndex = firstIdx
		return
	}

	// Merge entries carefully: only truncate where a conflicting term exists!
	for i, entry := range args.Entries {
		pos := args.PrevLogIndex + 1 + i
		if pos < len(rf.log) {
			if rf.log[pos].Term != entry.Term {
				rf.log = rf.log[:pos]
				rf.log = append(rf.log, args.Entries[i:]...)
				break
			}
		} else {
			rf.log = append(rf.log, args.Entries[i:]...)
			break
		}
	}

	if args.LeaderCommit > rf.commitIndex {
		lastNew := len(rf.log) - 1
		target := args.LeaderCommit
		if lastNew < target {
			target = lastNew
		}
		if target > rf.commitIndex {
			rf.commitIndex = target
			if rf.tracer != nil {
				rf.tracer.EmitCommit(rf.nodeID, rf.currentTerm, rf.commitIndex,
					fmt.Sprintf("%s commitIdx=%d", rf.nodeID, rf.commitIndex))
			}
			rf.applyCond.Signal()
		}
	}

	reply.Success = true
}

func (rf *RaftNode) advanceLeaderCommitLocked() {
	quorum := len(rf.peers)/2 + 1
	for n := len(rf.log) - 1; n > rf.commitIndex; n-- {
		// §5.4.2 Figure-8 Safety Rule: only commit entries from currentTerm by counting replicas!
		if rf.log[n].Term != rf.currentTerm {
			continue
		}
		count := 1
		for i := range rf.peers {
			if i != rf.me && rf.matchIndex[i] >= n {
				count++
			}
		}
		if count >= quorum {
			rf.commitIndex = n
			if rf.tracer != nil {
				rf.tracer.EmitCommit(rf.nodeID, rf.currentTerm, rf.commitIndex,
					fmt.Sprintf("Leader %s committed idx=%d", rf.nodeID, rf.commitIndex))
			}
			rf.applyCond.Signal()
			break
		}
	}
}

func (rf *RaftNode) replicateToPeer(peer int) {
	rf.mu.Lock()
	if rf.role != "Leader" || rf.dead.Load() {
		rf.mu.Unlock()
		return
	}
	nextIdx := rf.nextIndex[peer]
	if nextIdx < 1 {
		nextIdx = 1
	}
	if nextIdx > len(rf.log) {
		nextIdx = len(rf.log)
	}
	prevIdx := nextIdx - 1
	prevTerm := rf.log[prevIdx].Term
	entries := make([]LogEntry, len(rf.log[nextIdx:]))
	copy(entries, rf.log[nextIdx:])
	args := &AppendEntriesArgs{
		Term:         rf.currentTerm,
		LeaderID:     rf.me,
		PrevLogIndex: prevIdx,
		PrevLogTerm:  prevTerm,
		Entries:      entries,
		LeaderCommit: rf.commitIndex,
	}
	rf.mu.Unlock()

	var reply AppendEntriesReply
	if !rf.peers[peer].Call("RaftNode.AppendEntries", args, &reply) {
		return
	}

	rf.mu.Lock()
	defer rf.mu.Unlock()

	if reply.Term > rf.currentTerm {
		rf.stepDownLocked(reply.Term)
		rf.resetTimerLocked()
		return
	}
	if rf.role != "Leader" || rf.currentTerm != args.Term {
		return
	}

	if reply.Success {
		newMatch := args.PrevLogIndex + len(args.Entries)
		if newMatch > rf.matchIndex[peer] {
			rf.matchIndex[peer] = newMatch
			rf.nextIndex[peer] = newMatch + 1
		}
		rf.advanceLeaderCommitLocked()
	} else {
		// Fast conflict backtracking using ConflictTerm / ConflictIndex.
		if reply.ConflictTerm == -1 {
			rf.nextIndex[peer] = reply.ConflictIndex
		} else {
			found := -1
			for idx := len(rf.log) - 1; idx >= 1; idx-- {
				if rf.log[idx].Term == reply.ConflictTerm {
					found = idx
					break
				}
			}
			if found != -1 {
				rf.nextIndex[peer] = found + 1
			} else {
				rf.nextIndex[peer] = reply.ConflictIndex
			}
		}
		if rf.nextIndex[peer] < 1 {
			rf.nextIndex[peer] = 1
		}
	}
}

func (rf *RaftNode) replicateAll() {
	for i := range rf.peers {
		if i != rf.me {
			go rf.replicateToPeer(i)
		}
	}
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
					if rf.tracer != nil {
						rf.tracer.EmitNodeState(rf.nodeID, rf.currentTerm, "Leader", rf.commitIndex,
							fmt.Sprintf("n%d elected Leader term=%d", rf.me, rf.currentTerm), nil)
					}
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
