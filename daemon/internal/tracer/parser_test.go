package tracer

import "testing"

func TestParseLineTraceEventAndIndentedTrace(t *testing.T) {
	raw := `    TRACE_EVENT:{"seq":4,"ts_ms":25,"type":"rpc_send","src":"n0","dst":"n1","rpc":"Raft.RequestVote","term":2,"status":"sent","summary":"vote req"}`
	res := ParseLine(raw)
	if !res.IsTrace || res.Trace == nil {
		t.Fatalf("expected valid trace parse, got %+v", res)
	}
	if res.Trace.Seq != 4 || res.Trace.Src != "n0" || res.Trace.Dst != "n1" || res.Trace.Term != 2 {
		t.Fatalf("unexpected trace fields: %+v", res.Trace)
	}
}

func TestParseLineTestLifecycleAndRace(t *testing.T) {
	r1 := ParseLine("=== RUN   TestInitialLeaderElection")
	if r1.TestStatus == nil || r1.TestStatus.TestName != "TestInitialLeaderElection" || r1.TestStatus.Status != "running" {
		t.Fatalf("expected running status, got %+v", r1.TestStatus)
	}

	r2 := ParseLine("--- PASS: TestInitialLeaderElection (0.14s)")
	if r2.TestStatus == nil || r2.TestStatus.Status != "pass" || r2.TestStatus.Duration != "0.14s" {
		t.Fatalf("expected pass status, got %+v", r2.TestStatus)
	}

	r3 := ParseLine("WARNING: DATA RACE")
	if !r3.RaceDetected {
		t.Fatalf("expected race detection flag to be true")
	}
}
