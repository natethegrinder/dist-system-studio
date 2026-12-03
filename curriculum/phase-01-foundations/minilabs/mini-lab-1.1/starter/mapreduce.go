package minilab

import (
	"fmt"
	"sync"
	"time"

	"distsys.studio/curriculum/pkg/simnet"
)

// TaskKind identifies what action a worker should take next.
type TaskKind string

const (
	TaskMap    TaskKind = "Map"
	TaskReduce TaskKind = "Reduce"
	TaskWait   TaskKind = "Wait"
	TaskExit   TaskKind = "Exit"
)

// TaskStatus tracks lifecycle state per Map or Reduce shard.
type TaskStatus int

const (
	StatusIdle TaskStatus = iota
	StatusInProgress
	StatusCompleted
)

// TaskSlot stores metadata for one Map or Reduce task inside the Coordinator.
type TaskSlot struct {
	ID        int
	Input     string
	Status    TaskStatus
	WorkerID  string
	Attempt   int
	StartTime time.Time
}

// RequestTaskArgs is sent by a Worker polling for work.
type RequestTaskArgs struct {
	WorkerID string
}

// RequestTaskReply instructs the Worker which task to run.
type RequestTaskReply struct {
	Kind    TaskKind
	TaskID  int
	Input   string
	NMap    int
	NReduce int
	Attempt int
}

func (r *RequestTaskReply) TraceSummary() (int, string) {
	return 0, fmt.Sprintf("assign=%s#%d", r.Kind, r.TaskID)
}

// ReportTaskArgs notifies the Coordinator that a Worker finished a task.
type ReportTaskArgs struct {
	WorkerID string
	Kind     TaskKind
	TaskID   int
	Attempt  int
	Output   map[string]int
}

func (a *ReportTaskArgs) TraceSummary() (int, string) {
	return 0, fmt.Sprintf("report=%s#%d by %s", a.Kind, a.TaskID, a.WorkerID)
}

// ReportTaskReply acknowledges task completion.
type ReportTaskReply struct {
	Accepted bool
}

// Coordinator manages Map and Reduce phases, worker leases, and final outputs.
type Coordinator struct {
	mu          sync.Mutex
	tracer      *simnet.Tracer
	mapTasks    []TaskSlot
	reduceTasks []TaskSlot
	nReduce     int
	taskTimeout time.Duration

	intermediate map[int]map[string][]int
	finalCounts  map[string]int
}

// NewCoordinator initializes a MapReduce Coordinator for len(inputs) Map tasks and nReduce buckets.
func NewCoordinator(inputs []string, nReduce int, taskTimeout time.Duration, tracer *simnet.Tracer) *Coordinator {
	c := &Coordinator{
		tracer:       tracer,
		mapTasks:     make([]TaskSlot, len(inputs)),
		reduceTasks:  make([]TaskSlot, nReduce),
		nReduce:      nReduce,
		taskTimeout:  taskTimeout,
		intermediate: make(map[int]map[string][]int),
		finalCounts:  make(map[string]int),
	}
	for i, in := range inputs {
		c.mapTasks[i] = TaskSlot{ID: i, Input: in, Status: StatusIdle}
	}
	for r := 0; r < nReduce; r++ {
		c.reduceTasks[r] = TaskSlot{ID: r, Status: StatusIdle}
		c.intermediate[r] = make(map[string][]int)
	}
	return c
}

// RequestTask assigns Map tasks, holds workers at the Map->Reduce barrier,
// re-issues timed-out straggler tasks, and signals Exit when all work finishes.
//
// LAB EXERCISE:
//  1. Lock c.mu so concurrent worker RPCs cannot race on task slices.
//  2. Scan c.mapTasks: if a task is StatusIdle OR its lease expired
//     (time.Since(slot.StartTime) > c.taskTimeout), mark StatusInProgress,
//     record StartTime/Attempt/WorkerID, and return TaskMap.
//  3. If any Map task is still InProgress, return TaskWait (phase barrier!).
//  4. Once all Map tasks are Completed, apply the same Idle / timeout logic
//     to c.reduceTasks, returning TaskWait until all Reduce tasks complete,
//     and finally return TaskExit.
func (c *Coordinator) RequestTask(args *RequestTaskArgs, reply *RequestTaskReply) {
	c.mu.Lock()
	defer c.mu.Unlock()

	reply.NMap = len(c.mapTasks)
	reply.NReduce = c.nReduce

	// Starter scaffold dispatches only Idle Map tasks without timeout recovery or Reduce phase.
	for i := range c.mapTasks {
		slot := &c.mapTasks[i]
		if slot.Status == StatusIdle {
			slot.Status = StatusInProgress
			slot.WorkerID = args.WorkerID
			slot.Attempt++
			slot.StartTime = time.Now()
			reply.Kind = TaskMap
			reply.TaskID = slot.ID
			reply.Input = slot.Input
			reply.Attempt = slot.Attempt
			return
		}
	}
	reply.Kind = TaskExit
}

// ReportTask records deterministic Map or Reduce output idempotently.
//
// LAB EXERCISE:
//  1. Guard state with c.mu.
//  2. Ignore duplicate reports if slot.Status == StatusCompleted so late
//     stragglers never double-count words!
//  3. For TaskMap: partition args.Output keys into c.intermediate[ihash(word)%c.nReduce].
//  4. For TaskReduce: store reduced totals into c.finalCounts.
func (c *Coordinator) ReportTask(args *ReportTaskArgs, reply *ReportTaskReply) {
	c.mu.Lock()
	defer c.mu.Unlock()
	reply.Accepted = false
}

// ReadBucket returns a deep copy of intermediate counts for Reduce task bucketID.
func (c *Coordinator) ReadBucket(bucketID int) map[string][]int {
	c.mu.Lock()
	defer c.mu.Unlock()
	out := make(map[string][]int)
	for k, vals := range c.intermediate[bucketID] {
		cp := make([]int, len(vals))
		copy(cp, vals)
		out[k] = cp
	}
	return out
}

// Done reports whether every Map and Reduce task has completed.
func (c *Coordinator) Done() bool {
	c.mu.Lock()
	defer c.mu.Unlock()
	for _, m := range c.mapTasks {
		if m.Status != StatusCompleted {
			return false
		}
	}
	for _, r := range c.reduceTasks {
		if r.Status != StatusCompleted {
			return false
		}
	}
	return true
}

// Results returns a copy of the final reduced key counts.
func (c *Coordinator) Results() map[string]int {
	c.mu.Lock()
	defer c.mu.Unlock()
	cp := make(map[string]int, len(c.finalCounts))
	for k, v := range c.finalCounts {
		cp[k] = v
	}
	return cp
}

func ihash(s string) int {
	h := 2166136261
	for i := 0; i < len(s); i++ {
		h ^= int(s[i])
		h *= 16777619
	}
	if h < 0 {
		h = -h
	}
	return h
}
