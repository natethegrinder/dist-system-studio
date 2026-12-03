package simnet

import (
	"bytes"
	"strings"
	"testing"
)

type echoArgs struct {
	Term    int
	Payload []string
}

type echoReply struct {
	Term int
	Out  string
}

type echoService struct{}

func (s *echoService) Echo(args *echoArgs, reply *echoReply) {
	if len(args.Payload) > 0 {
		args.Payload[0] = "MUTATED_ON_SERVER"
	}
	reply.Term = args.Term + 1
	reply.Out = strings.Join(args.Payload, ",")
}

func TestSimnetReliableAndGobIsolation(t *testing.T) {
	var buf bytes.Buffer
	tr := NewTracer(&buf)
	net := NewNetworkWithTracer(tr)
	defer net.Close()

	net.Register("srv-1", &echoService{})
	end := net.Endpoint("cli-1", "srv-1")

	orig := []string{"hello", "world"}
	args := &echoArgs{Term: 3, Payload: orig}
	var reply echoReply

	if ok := end.Call("echoService.Echo", args, &reply); !ok {
		t.Fatalf("expected reliable RPC call to succeed")
	}
	if orig[0] != "hello" {
		t.Fatalf("gob isolation violated: caller slice mutated to %v", orig)
	}
	if reply.Term != 4 {
		t.Fatalf("expected reply term 4, got %d", reply.Term)
	}

	out := buf.String()
	if !strings.Contains(out, TracePrefix) {
		t.Fatalf("expected TRACE_EVENT output, got %q", out)
	}
	if len(tr.Events()) < 3 {
		t.Fatalf("expected >= 3 trace events (send, deliver, reply), got %d", len(tr.Events()))
	}
}

func TestSimnetPartitionAndCrashRecovery(t *testing.T) {
	var buf bytes.Buffer
	net := NewNetworkWithTracer(NewTracer(&buf))
	defer net.Close()

	net.Register("n0", &echoService{})
	net.Register("n1", &echoService{})
	end01 := net.Endpoint("n0", "n1")

	net.Partition([]string{"n0"}, []string{"n1"})
	var rep echoReply
	if end01.Call("echoService.Echo", &echoArgs{Term: 1}, &rep) {
		t.Fatalf("expected call across partition to fail")
	}

	net.Heal()
	if !end01.Call("echoService.Echo", &echoArgs{Term: 1}, &rep) {
		t.Fatalf("expected call after Heal to succeed")
	}

	net.Crash("n1")
	if end01.Call("echoService.Echo", &echoArgs{Term: 1}, &rep) {
		t.Fatalf("expected call to crashed node to fail")
	}

	net.Recover("n1")
	if !end01.Call("echoService.Echo", &echoArgs{Term: 1}, &rep) {
		t.Fatalf("expected call after Recover to succeed")
	}
}
