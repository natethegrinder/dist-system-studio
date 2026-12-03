package simnet

import (
	"bytes"
	"encoding/gob"
	"fmt"
	"math/rand"
	"os"
	"reflect"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"
)

// TraceSummarizer can be optionally implemented by RPC argument or reply structs
// to attach protocol term numbers and concise labels to TRACE_EVENT records.
type TraceSummarizer interface {
	TraceSummary() (term int, summary string)
}

type methodDef struct {
	method    reflect.Method
	argType   reflect.Type
	replyType reflect.Type
}

// Service wraps a Go receiver's exported RPC methods (func(args *T, reply *R)).
type Service struct {
	name    string
	rcvr    reflect.Value
	methods map[string]methodDef
}

// MakeService inspects rcvr and registers exported methods matching
// func(rcvr, *Args, *Reply) with no return values.
func MakeService(rcvr any) *Service {
	svc := &Service{
		methods: make(map[string]methodDef),
	}
	rcvrType := reflect.TypeOf(rcvr)
	svc.rcvr = reflect.ValueOf(rcvr)
	svc.name = reflect.Indirect(svc.rcvr).Type().Name()

	for m := 0; m < rcvrType.NumMethod(); m++ {
		method := rcvrType.Method(m)
		mtype := method.Type
		if method.PkgPath != "" || mtype.NumIn() != 3 || mtype.NumOut() != 0 {
			continue
		}
		argType := mtype.In(1)
		replyType := mtype.In(2)
		if replyType.Kind() != reflect.Pointer {
			continue
		}
		svc.methods[method.Name] = methodDef{
			method:    method,
			argType:   argType,
			replyType: replyType,
		}
	}
	return svc
}

func (svc *Service) dispatch(methName string, reqBytes []byte) ([]byte, any, bool) {
	md, ok := svc.methods[methName]
	if !ok {
		return nil, nil, false
	}

	var argVal reflect.Value
	isPtr := false
	if md.argType.Kind() == reflect.Pointer {
		argVal = reflect.New(md.argType.Elem())
		isPtr = true
	} else {
		argVal = reflect.New(md.argType)
	}

	dec := gob.NewDecoder(bytes.NewBuffer(reqBytes))
	if err := dec.Decode(argVal.Interface()); err != nil {
		return nil, nil, false
	}

	replyVal := reflect.New(md.replyType.Elem())
	inArg := argVal
	if !isPtr {
		inArg = argVal.Elem()
	}

	md.method.Func.Call([]reflect.Value{svc.rcvr, inArg, replyVal})

	var rb bytes.Buffer
	enc := gob.NewEncoder(&rb)
	if err := enc.Encode(replyVal.Interface()); err != nil {
		return nil, nil, false
	}
	return rb.Bytes(), replyVal.Interface(), true
}

// Server hosts one or more RPC Services on a simulated network node.
type Server struct {
	mu       sync.RWMutex
	services map[string]*Service
	count    atomic.Int64
}

// MakeServer constructs an empty RPC Server.
func MakeServer() *Server {
	return &Server{
		services: make(map[string]*Service),
	}
}

// AddService attaches a Service to the Server.
func (s *Server) AddService(svc *Service) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.services[svc.name] = svc
}

func (s *Server) dispatch(svcMeth string, reqBytes []byte) ([]byte, any, bool) {
	dot := strings.LastIndex(svcMeth, ".")
	if dot < 0 {
		return nil, nil, false
	}
	svcName := svcMeth[:dot]
	methName := svcMeth[dot+1:]

	s.mu.RLock()
	svc, ok := s.services[svcName]
	s.mu.RUnlock()
	if !ok {
		return nil, nil, false
	}
	s.count.Add(1)
	return svc.dispatch(methName, reqBytes)
}

// RPCCount returns total dispatched RPC invocations on this server.
func (s *Server) RPCCount() int64 {
	return s.count.Load()
}

// ClientEnd represents a directional simulated network link from Src to Dst.
type ClientEnd struct {
	src string
	dst string
	net *Network
}

// Call invokes svcMeth ("ServiceName.MethodName") synchronously over the
// simulated network. Returns true if a reply was delivered, or false if the
// request or reply was lost due to packet drop, partition, or node crash.
func (e *ClientEnd) Call(svcMeth string, args any, reply any) bool {
	return e.net.processCall(e.src, e.dst, svcMeth, args, reply)
}

// Network simulates an unreliable, partitionable message-passing fabric and
// emits structured TRACE_EVENT logs for visual Space-Time replay.
type Network struct {
	mu           sync.RWMutex
	rng          *rand.Rand
	rngMu        sync.Mutex
	tracer       *Tracer
	servers      map[string]*Server
	crashed      map[string]bool
	blockedLinks map[string]bool
	dropRate     float64
	replyDrop    float64
	maxDelayMs   int
	closed       atomic.Bool
	msgSeq       atomic.Uint64
	totalRPCs    atomic.Int64
}

// NewNetwork constructs a simulated Network initialized from optional
// fault-injection environment variables (SIM_DROP_RATE, SIM_DELAY_MS, SIM_PARTITION).
func NewNetwork() *Network {
	n := &Network{
		rng:          rand.New(rand.NewSource(time.Now().UnixNano())),
		tracer:       NewTracer(os.Stdout),
		servers:      make(map[string]*Server),
		crashed:      make(map[string]bool),
		blockedLinks: make(map[string]bool),
	}
	n.applyEnvDefaults()
	return n
}

// NewNetworkWithTracer constructs a Network with a custom Tracer (useful for unit tests).
func NewNetworkWithTracer(tracer *Tracer) *Network {
	n := NewNetwork()
	if tracer != nil {
		n.tracer = tracer
	}
	return n
}

func (n *Network) applyEnvDefaults() {
	if v := strings.TrimSpace(os.Getenv("SIM_DROP_RATE")); v != "" {
		if f, err := strconv.ParseFloat(v, 64); err == nil && f >= 0 && f <= 1 {
			n.dropRate = f
			n.replyDrop = f * 0.5
		}
	}
	if v := strings.TrimSpace(os.Getenv("SIM_DELAY_MS")); v != "" {
		if d, err := strconv.Atoi(v); err == nil && d >= 0 {
			n.maxDelayMs = d
		}
	}
}

// ApplyEnvPartition applies SIM_PARTITION (format: "n0,n1|n2,n3") if set.
func (n *Network) ApplyEnvPartition() {
	spec := strings.TrimSpace(os.Getenv("SIM_PARTITION"))
	if spec == "" {
		return
	}
	rawGroups := strings.Split(spec, "|")
	var groups [][]string
	for _, rg := range rawGroups {
		var grp []string
		for _, member := range strings.Split(rg, ",") {
			m := strings.TrimSpace(member)
			if m != "" {
				grp = append(grp, m)
			}
		}
		if len(grp) > 0 {
			groups = append(groups, grp)
		}
	}
	if len(groups) >= 2 {
		n.Partition(groups...)
	}
}

// Tracer returns the network's structured event Tracer.
func (n *Network) Tracer() *Tracer {
	return n.tracer
}

// Close shuts down the network so in-flight RPCs fail fast.
func (n *Network) Close() {
	n.closed.Store(true)
}

// AddServer registers a named Server node on the network.
func (n *Network) AddServer(nodeName string, srv *Server) {
	n.mu.Lock()
	defer n.mu.Unlock()
	n.servers[nodeName] = srv
}

// Register is a convenience helper wrapping rcvr in a Service + Server on nodeName.
func (n *Network) Register(nodeName string, rcvr any) *Server {
	srv := MakeServer()
	srv.AddService(MakeService(rcvr))
	n.AddServer(nodeName, srv)
	return srv
}

// Endpoint creates a directional ClientEnd from srcNode to dstNode.
func (n *Network) Endpoint(srcNode, dstNode string) *ClientEnd {
	return &ClientEnd{
		src: srcNode,
		dst: dstNode,
		net: n,
	}
}

// SetDropRate configures request and reply packet loss probabilities [0.0, 1.0].
func (n *Network) SetDropRate(reqDrop, replyDrop float64) {
	n.mu.Lock()
	defer n.mu.Unlock()
	n.dropRate = reqDrop
	n.replyDrop = replyDrop
}

// SetReliable toggles reliable zero-drop delivery while preserving env overrides if > 0.
func (n *Network) SetReliable(reliable bool) {
	n.mu.Lock()
	defer n.mu.Unlock()
	if reliable {
		n.dropRate = 0
		n.replyDrop = 0
		if v := strings.TrimSpace(os.Getenv("SIM_DROP_RATE")); v != "" {
			if f, err := strconv.ParseFloat(v, 64); err == nil && f > 0 {
				n.dropRate = f
				n.replyDrop = f * 0.5
			}
		}
	} else {
		if n.dropRate < 0.2 {
			n.dropRate = 0.2
			n.replyDrop = 0.1
		}
	}
}

// SetMaxDelayMs sets random one-way RPC jitter in [0, maxMs] milliseconds.
func (n *Network) SetMaxDelayMs(maxMs int) {
	n.mu.Lock()
	defer n.mu.Unlock()
	n.maxDelayMs = maxMs
}

// Crash marks a node as crashed (drops all inbound and outbound RPCs).
func (n *Network) Crash(nodeName string) {
	n.mu.Lock()
	n.crashed[nodeName] = true
	n.mu.Unlock()

	n.tracer.Emit(TraceEvent{
		Type:    EventNodeCrash,
		Src:     nodeName,
		Status:  "crashed",
		Summary: fmt.Sprintf("%s crashed", nodeName),
	})
}

// Recover restores a crashed node to active service.
func (n *Network) Recover(nodeName string) {
	n.mu.Lock()
	delete(n.crashed, nodeName)
	n.mu.Unlock()

	n.tracer.Emit(TraceEvent{
		Type:    EventNodeRecover,
		Src:     nodeName,
		Status:  "alive",
		Summary: fmt.Sprintf("%s recovered", nodeName),
	})
}

// IsCrashed reports whether nodeName is currently marked crashed.
func (n *Network) IsCrashed(nodeName string) bool {
	n.mu.RLock()
	defer n.mu.RUnlock()
	return n.crashed[nodeName]
}

// Partition isolates groups of nodes from each other while preserving intra-group links.
func (n *Network) Partition(groups ...[]string) {
	n.mu.Lock()
	n.blockedLinks = make(map[string]bool)
	for i := 0; i < len(groups); i++ {
		for j := 0; j < len(groups); j++ {
			if i == j {
				continue
			}
			for _, a := range groups[i] {
				for _, b := range groups[j] {
					n.blockedLinks[linkKey(a, b)] = true
				}
			}
		}
	}
	n.mu.Unlock()

	parts := make([]string, len(groups))
	for i, g := range groups {
		parts[i] = "[" + strings.Join(g, ",") + "]"
	}
	n.tracer.Emit(TraceEvent{
		Type:    EventPartition,
		Status:  "partitioned",
		Summary: "Network partitioned: " + strings.Join(parts, " | "),
		Payload: map[string]any{"groups": groups},
	})
}

// Heal removes all active network partitions.
func (n *Network) Heal() {
	n.mu.Lock()
	n.blockedLinks = make(map[string]bool)
	n.mu.Unlock()

	n.tracer.Emit(TraceEvent{
		Type:    EventHeal,
		Status:  "healed",
		Summary: "Network healed (all links restored)",
	})
}

// TotalRPCs returns total RPC attempts sent across the network.
func (n *Network) TotalRPCs() int64 {
	return n.totalRPCs.Load()
}

func linkKey(src, dst string) string {
	return src + "->" + dst
}

func (n *Network) randFloat() float64 {
	n.rngMu.Lock()
	defer n.rngMu.Unlock()
	return n.rng.Float64()
}

func (n *Network) randIntn(limit int) int {
	if limit <= 0 {
		return 0
	}
	n.rngMu.Lock()
	defer n.rngMu.Unlock()
	return n.rng.Intn(limit)
}

func summarizeRPCValue(v any) (int, string) {
	if v == nil {
		return 0, ""
	}
	if ts, ok := v.(TraceSummarizer); ok {
		return ts.TraceSummary()
	}
	rv := reflect.ValueOf(v)
	if rv.Kind() == reflect.Pointer {
		if rv.IsNil() {
			return 0, ""
		}
		rv = rv.Elem()
	}
	if rv.Kind() != reflect.Struct {
		return 0, ""
	}
	term := 0
	if tf := rv.FieldByName("Term"); tf.IsValid() && tf.CanInt() {
		term = int(tf.Int())
	}
	return term, ""
}

func (n *Network) sleepJitter(maxMs int) {
	if maxMs <= 0 || n.closed.Load() {
		return
	}
	ms := n.randIntn(maxMs + 1)
	if ms > 0 {
		time.Sleep(time.Duration(ms) * time.Millisecond)
	}
}

func (n *Network) processCall(src, dst, svcMeth string, args any, reply any) bool {
	if n.closed.Load() {
		return false
	}
	n.totalRPCs.Add(1)
	msgID := fmt.Sprintf("m-%d", n.msgSeq.Add(1))

	var reqBuf bytes.Buffer
	if err := gob.NewEncoder(&reqBuf).Encode(args); err != nil {
		return false
	}
	reqTerm, reqSummary := summarizeRPCValue(args)
	if reqSummary == "" {
		reqSummary = svcMeth
	}

	n.mu.RLock()
	srcCrashed := n.crashed[src]
	dstCrashed := n.crashed[dst]
	partitioned := n.blockedLinks[linkKey(src, dst)]
	dropProb := n.dropRate
	replyDropProb := n.replyDrop
	maxDelay := n.maxDelayMs
	srv := n.servers[dst]
	n.mu.RUnlock()

	if srcCrashed {
		return false
	}

	n.tracer.Emit(TraceEvent{
		Type:    EventRPCSend,
		Src:     src,
		Dst:     dst,
		RPC:     svcMeth,
		Term:    reqTerm,
		MsgID:   msgID,
		Status:  "sent",
		Summary: reqSummary,
	})

	n.sleepJitter(maxDelay)
	if n.closed.Load() {
		return false
	}

	if dstCrashed || partitioned || srv == nil {
		reason := "unreachable"
		if dstCrashed {
			reason = "dst_crashed"
		} else if partitioned {
			reason = "partitioned"
		}
		n.tracer.Emit(TraceEvent{
			Type:    EventRPCDrop,
			Src:     src,
			Dst:     dst,
			RPC:     svcMeth,
			Term:    reqTerm,
			MsgID:   msgID,
			Status:  reason,
			Summary: fmt.Sprintf("%s dropped (%s)", svcMeth, reason),
		})
		return false
	}

	if dropProb > 0 && n.randFloat() < dropProb {
		n.tracer.Emit(TraceEvent{
			Type:    EventRPCDrop,
			Src:     src,
			Dst:     dst,
			RPC:     svcMeth,
			Term:    reqTerm,
			MsgID:   msgID,
			Status:  "packet_loss",
			Summary: fmt.Sprintf("%s request lost", svcMeth),
		})
		return false
	}

	n.tracer.Emit(TraceEvent{
		Type:    EventRPCDeliver,
		Src:     src,
		Dst:     dst,
		RPC:     svcMeth,
		Term:    reqTerm,
		MsgID:   msgID,
		Status:  "delivered",
		Summary: reqSummary,
	})

	repBytes, repVal, ok := srv.dispatch(svcMeth, reqBuf.Bytes())
	if !ok {
		return false
	}

	n.sleepJitter(maxDelay)
	if n.closed.Load() {
		return false
	}

	repTerm, repSummary := summarizeRPCValue(repVal)
	if repTerm == 0 {
		repTerm = reqTerm
	}
	if repSummary == "" {
		repSummary = svcMeth + " reply"
	}

	n.mu.RLock()
	stillBlocked := n.crashed[src] || n.crashed[dst] || n.blockedLinks[linkKey(dst, src)]
	n.mu.RUnlock()

	if stillBlocked || (replyDropProb > 0 && n.randFloat() < replyDropProb) {
		n.tracer.Emit(TraceEvent{
			Type:    EventRPCReply,
			Src:     dst,
			Dst:     src,
			RPC:     svcMeth,
			Term:    repTerm,
			MsgID:   msgID,
			Status:  "dropped",
			Summary: fmt.Sprintf("%s reply lost (handler already ran!)", svcMeth),
		})
		return false
	}

	if err := gob.NewDecoder(bytes.NewBuffer(repBytes)).Decode(reply); err != nil {
		return false
	}

	n.tracer.Emit(TraceEvent{
		Type:    EventRPCReply,
		Src:     dst,
		Dst:     src,
		RPC:     svcMeth,
		Term:    repTerm,
		MsgID:   msgID,
		Status:  "ok",
		Summary: repSummary,
	})
	return true
}
