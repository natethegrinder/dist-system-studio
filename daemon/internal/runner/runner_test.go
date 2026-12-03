package runner

import (
	"context"
	"os"
	"path/filepath"
	"sync"
	"testing"
	"time"

	"distsys.studio/daemon/internal/tracer"
)

func TestRunnerExecutesTracesAndTerminatesHungProcessGroup(t *testing.T) {
	tmp := t.TempDir()

	goMod := "module example.com/testlab\n\ngo 1.22\n"
	if err := os.WriteFile(filepath.Join(tmp, "go.mod"), []byte(goMod), 0o644); err != nil {
		t.Fatal(err)
	}

	testSrc := `package testlab

import (
	"fmt"
	"os"
	"testing"
	"time"
)

func TestTraceAndEnv(t *testing.T) {
	if os.Getenv("SIM_DROP_RATE") == "" {
		t.Fatal("missing SIM_DROP_RATE")
	}
	fmt.Println("TRACE_EVENT:{\"seq\":1,\"ts_ms\":5,\"type\":\"rpc_send\",\"src\":\"a\",\"dst\":\"b\",\"rpc\":\"Ping\",\"term\":1}")
}

func TestHungLoop(t *testing.T) {
	if os.Getenv("SIM_PARTITION") == "hang" {
		for {
			time.Sleep(50 * time.Millisecond)
		}
	}
}
`
	if err := os.WriteFile(filepath.Join(tmp, "sample_test.go"), []byte(testSrc), 0o644); err != nil {
		t.Fatal(err)
	}

	var (
		mu       sync.Mutex
		traces   []tracer.TraceEvent
		statuses []tracer.TestStatusEvent
	)

	res, err := Execute(context.Background(), RunOptions{
		WorkDir:     tmp,
		Race:        false,
		TestFilter:  "TestTraceAndEnv",
		Timeout:     15 * time.Second,
		SimDropRate: 0.2,
		OnTrace: func(ev tracer.TraceEvent) {
			mu.Lock()
			traces = append(traces, ev)
			mu.Unlock()
		},
		OnTestStatus: func(st tracer.TestStatusEvent) {
			mu.Lock()
			statuses = append(statuses, st)
			mu.Unlock()
		},
	})
	if err != nil {
		t.Fatalf("Execute failed: %v", err)
	}
	if !res.Passed || res.TraceCount != 1 || len(traces) != 1 {
		t.Fatalf("expected pass with 1 trace, got res=%+v traces=%d", res, len(traces))
	}
	if len(statuses) < 2 {
		t.Fatalf("expected running + pass test status events, got %+v", statuses)
	}

	// Verify hung goroutine test is cleanly killed by process-group timeout!
	hangRes, err := Execute(context.Background(), RunOptions{
		WorkDir:      tmp,
		TestFilter:   "TestHungLoop",
		SimPartition: "hang",
		Timeout:      600 * time.Millisecond,
	})
	if err != nil {
		t.Fatalf("Execute timeout run returned unexpected error: %v", err)
	}
	if hangRes.Passed || !hangRes.TimedOut {
		t.Fatalf("expected TimedOut=true and Passed=false, got %+v", hangRes)
	}
}
