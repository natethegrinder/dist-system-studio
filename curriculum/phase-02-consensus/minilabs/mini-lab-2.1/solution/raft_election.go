package minilab

import (
	"fmt"
	"math/rand"
	"sync"
	"sync/atomic"
	"time"

	"distsys.studio/curriculum/pkg/simnet"
)

// Role enumerates Raft peer states.
type Role string

const (
	RoleFollower  Role = "Follower"
	RoleCandidate Role = "Candidate"
	RoleLeader    Role = "Leader"
)

// LogItem represents a single Raft log entry (index 0 is a dummy sentinel entry).
type LogItem struct {
	Term    int
	Command any
}

// RequestVoteArgs mirrors Figure 2 of the Raft paper.
type RequestVoteArgs struct {
	Term         int
	CandidateID  int
	LastLogIndex int
	LastLogTerm  int
}

func (a *RequestVoteArgs) TraceSummary() (int, string) {
	return a.Term, fmt.Sprintf("RV cand=%d term=%d last=(%d,%d)", a.CandidateID, a.Term, a.LastLogIndex, a.LastLogTerm)
}

// RequestVoteReply mirrors Figure 2 of the Raft paper.
type RequestVoteReply struct {
	Term        int
	VoteGranted bool
}

func (r *RequestVoteReply) TraceSummary() (int, string) {
	return r.Term, fmt.Sprintf("RV reply term=%d granted=%v", r.Term, r.VoteGranted)
}

// HeartbeatArgs carries leader heartbeats (empty AppendEntries).
type HeartbeatArgs struct {
	Term     int
	LeaderID int
}

func (a *HeartbeatArgs) TraceSummary() (int, string) {
	return a.Term, fmt.Sprintf("HB leader=%d term=%d", a.LeaderID, a.Term)
}

// HeartbeatReply returns follower's currentTerm.
type HeartbeatReply struct {
	Term    int
	Success bool
}

// RaftPeer implements Raft leader election and heartbeating.
type RaftPeer struct {
	mu     sync.Mutex
	peers  []*simnet.ClientEnd
	me     int
	nodeID string
	tracer *simnet.Tracer
	dead   atomic.Bool
	rng    *rand.Rand

	currentTerm     int
	votedFor        int
	role            Role
	log             []LogItem
	lastReset       time.Time
	electionTimeout time.Duration
}

// NewRaftPeer starts a Raft peer participating in leader election.
func NewRaftPeer(me int, peers []*simnet.ClientEnd, initialLog []LogItem, tracer *simnet.Tracer) *RaftPeer {
	logEntries := []LogItem{{Term: 0}}
	if len(initialLog) > 0 {
		logEntries = make([]LogItem, len(initialLog))
		copy(logEntries, initialLog)
	}
	rf := &RaftPeer{
		peers:       peers,
		me:          me,
		nodeID:      fmt.Sprintf("n%d", me),
		tracer:      tracer,
		rng:         rand.New(rand.NewSource(time.Now().UnixNano() + int64(me)*9973)),
		currentTerm: 0,
		votedFor:    -1,
		role:        RoleFollower,
		log:         logEntries,
		lastReset:   time.Now(),
	}
	rf.resetElectionTimerLocked()
	rf.emitStateLocked("initialized")
	go rf.ticker()
	return rf
}

// GetState returns (currentTerm, isLeader) safely for test harnesses.
func (rf *RaftPeer) GetState() (int, bool) {
	rf.mu.Lock()
	defer rf.mu.Unlock()
	return rf.currentTerm, rf.role == RoleLeader && !rf.dead.Load()
}

// Kill stops background election/heartbeat loops on this peer.
func (rf *RaftPeer) Kill() {
	rf.dead.Store(true)
}

func (rf *RaftPeer) resetElectionTimerLocked() {
	rf.lastReset = time.Now()
	rf.electionTimeout = time.Duration(165+rf.rng.Intn(155)) * time.Millisecond
}

func (rf *RaftPeer) lastLogIndexAndTermLocked() (int, int) {
	idx := len(rf.log) - 1
	return idx, rf.log[idx].Term
}

func (rf *RaftPeer) stepDownLocked(newTerm int, reason string) {
	rf.currentTerm = newTerm
	rf.role = RoleFollower
	rf.votedFor = -1
	rf.emitStateLocked(reason)
}

func (rf *RaftPeer) emitStateLocked(reason string) {
	if rf.tracer != nil {
		lastIdx, lastTerm := rf.lastLogIndexAndTermLocked()
		rf.tracer.EmitNodeState(rf.nodeID, rf.currentTerm, string(rf.role), 0,
			fmt.Sprintf("%s term=%d (%s)", rf.role, rf.currentTerm, reason),
			map[string]any{"voted_for": rf.votedFor, "last_idx": lastIdx, "last_term": lastTerm})
	}
}

// RequestVote handles incoming candidate vote requests (§5.2 & §5.4.1).
func (rf *RaftPeer) RequestVote(args *RequestVoteArgs, reply *RequestVoteReply) {
	rf.mu.Lock()
	defer rf.mu.Unlock()

	if args.Term < rf.currentTerm {
		reply.Term = rf.currentTerm
		reply.VoteGranted = false
		return
	}

	if args.Term > rf.currentTerm {
		rf.stepDownLocked(args.Term, fmt.Sprintf("higher term from n%d", args.CandidateID))
	}
	reply.Term = rf.currentTerm

	myLastIdx, myLastTerm := rf.lastLogIndexAndTermLocked()
	upToDate := args.LastLogTerm > myLastTerm ||
		(args.LastLogTerm == myLastTerm && args.LastLogIndex >= myLastIdx)

	if (rf.votedFor == -1 || rf.votedFor == args.CandidateID) && upToDate {
		rf.votedFor = args.CandidateID
		rf.resetElectionTimerLocked()
		reply.VoteGranted = true
		rf.emitStateLocked(fmt.Sprintf("voted for n%d", args.CandidateID))
		return
	}

	reply.VoteGranted = false
}

// Heartbeat processes leader AppendEntries heartbeats.
func (rf *RaftPeer) Heartbeat(args *HeartbeatArgs, reply *HeartbeatReply) {
	rf.mu.Lock()
	defer rf.mu.Unlock()

	if args.Term < rf.currentTerm {
		reply.Term = rf.currentTerm
		reply.Success = false
		return
	}

	if args.Term > rf.currentTerm || rf.role != RoleFollower {
		rf.currentTerm = args.Term
		if rf.role != RoleFollower {
			rf.role = RoleFollower
			rf.emitStateLocked(fmt.Sprintf("recognized leader n%d", args.LeaderID))
		}
		if args.Term > rf.currentTerm {
			rf.votedFor = -1
		}
	}
	rf.resetElectionTimerLocked()
	reply.Term = rf.currentTerm
	reply.Success = true
}

func (rf *RaftPeer) startElection() {
	rf.mu.Lock()
	rf.role = RoleCandidate
	rf.currentTerm++
	rf.votedFor = rf.me
	rf.resetElectionTimerLocked()
	termStarted := rf.currentTerm
	lastIdx, lastTerm := rf.lastLogIndexAndTermLocked()
	rf.emitStateLocked("election timeout")
	rf.mu.Unlock()

	votes := 1
	quorum := len(rf.peers)/2 + 1

	for peerIdx := range rf.peers {
		if peerIdx == rf.me {
			continue
		}
		go func(target int) {
			args := &RequestVoteArgs{
				Term:         termStarted,
				CandidateID:  rf.me,
				LastLogIndex: lastIdx,
				LastLogTerm:  lastTerm,
			}
			var reply RequestVoteReply
			if !rf.peers[target].Call("RaftPeer.RequestVote", args, &reply) {
				return
			}

			rf.mu.Lock()
			defer rf.mu.Unlock()

			if reply.Term > rf.currentTerm {
				rf.stepDownLocked(reply.Term, "higher term in RV reply")
				rf.resetElectionTimerLocked()
				return
			}
			if rf.role != RoleCandidate || rf.currentTerm != termStarted {
				return
			}
			if reply.VoteGranted {
				votes++
				if votes >= quorum && rf.role == RoleCandidate {
					rf.role = RoleLeader
					rf.emitStateLocked("won quorum")
					go rf.broadcastHeartbeats(termStarted)
				}
			}
		}(peerIdx)
	}
}

func (rf *RaftPeer) broadcastHeartbeats(term int) {
	for peerIdx := range rf.peers {
		if peerIdx == rf.me {
			continue
		}
		go func(target int) {
			args := &HeartbeatArgs{
				Term:     term,
				LeaderID: rf.me,
			}
			var reply HeartbeatReply
			if !rf.peers[target].Call("RaftPeer.Heartbeat", args, &reply) {
				return
			}
			rf.mu.Lock()
			defer rf.mu.Unlock()
			if reply.Term > rf.currentTerm {
				rf.stepDownLocked(reply.Term, "higher term in HB reply")
				rf.resetElectionTimerLocked()
			}
		}(peerIdx)
	}
}

func (rf *RaftPeer) ticker() {
	lastHB := time.Time{}
	for !rf.dead.Load() {
		time.Sleep(15 * time.Millisecond)

		rf.mu.Lock()
		role := rf.role
		term := rf.currentTerm
		timedOut := role != RoleLeader && time.Since(rf.lastReset) >= rf.electionTimeout
		dueHB := role == RoleLeader && time.Since(lastHB) >= 45*time.Millisecond
		rf.mu.Unlock()

		if timedOut {
			rf.startElection()
		} else if dueHB {
			lastHB = time.Now()
			rf.broadcastHeartbeats(term)
		}
	}
}
