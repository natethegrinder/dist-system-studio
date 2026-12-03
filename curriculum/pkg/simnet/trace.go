package simnet

import (
	"encoding/json"
	"fmt"
	"io"
	"os"
	"sync"
	"sync/atomic"
	"time"
)

// TracePrefix marks structured JSON trace lines on stdout so the DistSys Studio
// daemon can stream both human-readable logs and visual Space-Time events.
const TracePrefix = "TRACE_EVENT:"

// EventType enumerates all structured trace event categories rendered by the UI.
type EventType string

const (
	EventNodeState   EventType = "node_state"
	EventRPCSend     EventType = "rpc_send"
	EventRPCDeliver  EventType = "rpc_deliver"
	EventRPCDrop     EventType = "rpc_drop"
	EventRPCReply    EventType = "rpc_reply"
	EventNodeCrash   EventType = "node_crash"
	EventNodeRecover EventType = "node_recover"
	EventPartition   EventType = "partition"
	EventHeal        EventType = "heal"
	EventTask        EventType = "task_event"
	EventCommit      EventType = "commit"
)

// TraceEvent represents a single Space-Time protocol transition or message event.
type TraceEvent struct {
	Seq     uint64         `json:"seq"`
	TsMs    int64          `json:"ts_ms"`
	Type    EventType      `json:"type"`
	Src     string         `json:"src,omitempty"`
	Dst     string         `json:"dst,omitempty"`
	RPC     string         `json:"rpc,omitempty"`
	Term    int            `json:"term,omitempty"`
	MsgID   string         `json:"msg_id,omitempty"`
	Status  string         `json:"status,omitempty"`
	Summary string         `json:"summary,omitempty"`
	Payload map[string]any `json:"payload,omitempty"`
}

// Tracer emits thread-safe, monotonically ordered TRACE_EVENT JSON lines.
type Tracer struct {
	mu      sync.Mutex
	out     io.Writer
	start   time.Time
	seq     atomic.Uint64
	enabled atomic.Bool
	history []TraceEvent
}

// NewTracer creates a Tracer writing to stdout by default.
func NewTracer(out io.Writer) *Tracer {
	if out == nil {
		out = os.Stdout
	}
	t := &Tracer{
		out:   out,
		start: time.Now(),
	}
	t.enabled.Store(true)
	return t
}

// SetEnabled toggles trace output emission.
func (t *Tracer) SetEnabled(enabled bool) {
	t.enabled.Store(enabled)
}

// Emit records and writes a structured TraceEvent.
func (t *Tracer) Emit(ev TraceEvent) TraceEvent {
	if t == nil || !t.enabled.Load() {
		return ev
	}
	ev.Seq = t.seq.Add(1)
	ev.TsMs = time.Since(t.start).Milliseconds()

	data, err := json.Marshal(ev)
	if err != nil {
		return ev
	}

	t.mu.Lock()
	defer t.mu.Unlock()
	t.history = append(t.history, ev)
	_, _ = fmt.Fprintf(t.out, "%s%s\n", TracePrefix, string(data))
	return ev
}

// Events returns a snapshot copy of all recorded events in this Tracer.
func (t *Tracer) Events() []TraceEvent {
	t.mu.Lock()
	defer t.mu.Unlock()
	cp := make([]TraceEvent, len(t.history))
	copy(cp, t.history)
	return cp
}

// EmitNodeState records a node's state transition (e.g., Role, Term, CommitIndex).
func (t *Tracer) EmitNodeState(node string, term int, role string, commitIdx int, summary string, extra map[string]any) {
	payload := map[string]any{
		"role":         role,
		"term":         term,
		"commit_index": commitIdx,
	}
	for k, v := range extra {
		payload[k] = v
	}
	t.Emit(TraceEvent{
		Type:    EventNodeState,
		Src:     node,
		Term:    term,
		Status:  role,
		Summary: summary,
		Payload: payload,
	})
}

// EmitCommit records a committed state-machine entry on a node.
func (t *Tracer) EmitCommit(node string, term int, index int, summary string) {
	t.Emit(TraceEvent{
		Type:    EventCommit,
		Src:     node,
		Term:    term,
		Status:  "committed",
		Summary: summary,
		Payload: map[string]any{
			"index": index,
		},
	})
}

// EmitTask records a coordinator/worker task lifecycle transition.
func (t *Tracer) EmitTask(src, dst, taskType string, taskID int, state string, summary string) {
	t.Emit(TraceEvent{
		Type:    EventTask,
		Src:     src,
		Dst:     dst,
		Status:  state,
		Summary: summary,
		Payload: map[string]any{
			"task_type": taskType,
			"task_id":   taskID,
			"state":     state,
		},
	})
}
