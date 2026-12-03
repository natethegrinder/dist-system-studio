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

	// Intermediate[reduceBucket][key] = list of counts emitted by completed Map tasks.
	intermediate map[int]map[string][]int
	// FinalCounts[key] = reduced aggregate across all completed Reduce tasks.
	finalCounts map[string]int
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

// RequestTask assigns an available (or timed-out) Map task, waits at the barrier,
// assigns an available (or timed-out) Reduce task, or tells the worker to Exit.
func (c *Coordinator) RequestTask(args *RequestTaskArgs, reply *RequestTaskReply) {
	c.mu.Lock()
	defer c.mu.Unlock()

	now := time.Now()
	reply.NMap = len(c.mapTasks)
	reply.NReduce = c.nReduce

	// STEP 1: Check Map phase. Assign any Idle or timed-out InProgress Map task.
	// If any Map task is still InProgress (and not timed out), return TaskWait
	// so Reduce tasks never begin before the Map barrier completes.
	allMapsDone := true
	for i := range c.mapTasks {
		slot := &c.mapTasks[i]
		if slot.Status == StatusCompleted {
			continue
		}
		allMapsDone = false
		if slot.Status == StatusIdle || now.Sub(slot.StartTime) > c.taskTimeout {
			slot.Status = StatusInProgress
			slot.WorkerID = args.WorkerID
			slot.Attempt++
			slot.StartTime = now

			reply.Kind = TaskMap
			reply.TaskID = slot.ID
			reply.Input = slot.Input
			reply.Attempt = slot.Attempt
			if c.tracer != nil {
				c.tracer.EmitTask("coord", args.WorkerID, "Map", slot.ID, "assigned",
					fmt.Sprintf("Map#%d (attempt %d) -> %s", slot.ID, slot.Attempt, args.WorkerID))
			}
			return
		}
	}

	if !allMapsDone {
		reply.Kind = TaskWait
		return
	}

	// STEP 2: All Map tasks are Completed! Assign any Idle or timed-out Reduce task.
	allReducesDone := true
	for r := range c.reduceTasks {
		slot := &c.reduceTasks[r]
		if slot.Status == StatusCompleted {
			continue
		}
		allReducesDone = false
		if slot.Status == StatusIdle || now.Sub(slot.StartTime) > c.taskTimeout {
			slot.Status = StatusInProgress
			slot.WorkerID = args.WorkerID
			slot.Attempt++
			slot.StartTime = now

			reply.Kind = TaskReduce
			reply.TaskID = slot.ID
			reply.Attempt = slot.Attempt
			if c.tracer != nil {
				c.tracer.EmitTask("coord", args.WorkerID, "Reduce", slot.ID, "assigned",
					fmt.Sprintf("Reduce#%d (attempt %d) -> %s", slot.ID, slot.Attempt, args.WorkerID))
			}
			return
		}
	}

	if !allReducesDone {
		reply.Kind = TaskWait
		return
	}

	reply.Kind = TaskExit
}

// ReportTask records deterministic Map or Reduce output idempotently so late
// stragglers never double-count results.
func (c *Coordinator) ReportTask(args *ReportTaskArgs, reply *ReportTaskReply) {
	c.mu.Lock()
	defer c.mu.Unlock()

	switch args.Kind {
	case TaskMap:
		if args.TaskID < 0 || args.TaskID >= len(c.mapTasks) {
			return
		}
		slot := &c.mapTasks[args.TaskID]
		if slot.Status == StatusCompleted {
			// Ignore duplicate or late straggler completion idempotently.
			reply.Accepted = false
			return
		}
		slot.Status = StatusCompleted
		for word, cnt := range args.Output {
			bucket := ihash(word) % c.nReduce
			c.intermediate[bucket][word] = append(c.intermediate[bucket][word], cnt)
		}
		reply.Accepted = true
		if c.tracer != nil {
			c.tracer.EmitTask(args.WorkerID, "coord", "Map", slot.ID, "completed",
				fmt.Sprintf("Map#%d completed by %s", slot.ID, args.WorkerID))
		}

	case TaskReduce:
		if args.TaskID < 0 || args.TaskID >= len(c.reduceTasks) {
			return
		}
		slot := &c.reduceTasks[args.TaskID]
		if slot.Status == StatusCompleted {
			reply.Accepted = false
			return
		}
		slot.Status = StatusCompleted
		for word, total := range args.Output {
			c.finalCounts[word] = total
		}
		reply.Accepted = true
		if c.tracer != nil {
			c.tracer.EmitTask(args.WorkerID, "coord", "Reduce", slot.ID, "completed",
				fmt.Sprintf("Reduce#%d completed by %s", slot.ID, args.WorkerID))
		}
	}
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
