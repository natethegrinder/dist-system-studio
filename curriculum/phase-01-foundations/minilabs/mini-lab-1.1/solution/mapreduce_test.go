package minilab

import (
	"fmt"
	"strings"
	"sync"
	"testing"
	"time"

	"distsys.studio/curriculum/pkg/simnet"
)

func wordCountMap(doc string) map[string]int {
	out := make(map[string]int)
	for _, w := range strings.Fields(strings.ToLower(doc)) {
		clean := strings.Trim(w, ".,!?;:")
		if clean != "" {
			out[clean]++
		}
	}
	return out
}

func wordCountReduce(bucket map[string][]int) map[string]int {
	out := make(map[string]int, len(bucket))
	for k, vals := range bucket {
		sum := 0
		for _, v := range vals {
			sum += v
		}
		out[k] = sum
	}
	return out
}

func runWorkerLoop(workerID string, end *simnet.ClientEnd, coord *Coordinator, failFirstMap bool) {
	crashedOnce := false
	for {
		var reply RequestTaskReply
		if !end.Call("Coordinator.RequestTask", &RequestTaskArgs{WorkerID: workerID}, &reply) {
			time.Sleep(8 * time.Millisecond)
			continue
		}

		switch reply.Kind {
		case TaskMap:
			if failFirstMap && !crashedOnce {
				crashedOnce = true
				// Simulate a straggler that stalls past lease timeout and then reports late!
				time.Sleep(180 * time.Millisecond)
			}
			mapped := wordCountMap(reply.Input)
			for {
				var rep ReportTaskReply
				if end.Call("Coordinator.ReportTask", &ReportTaskArgs{
					WorkerID: workerID,
					Kind:     TaskMap,
					TaskID:   reply.TaskID,
					Attempt:  reply.Attempt,
					Output:   mapped,
				}, &rep) {
					break
				}
				time.Sleep(5 * time.Millisecond)
			}

		case TaskReduce:
			bucket := coord.ReadBucket(reply.TaskID)
			reduced := wordCountReduce(bucket)
			for {
				var rep ReportTaskReply
				if end.Call("Coordinator.ReportTask", &ReportTaskArgs{
					WorkerID: workerID,
					Kind:     TaskReduce,
					TaskID:   reply.TaskID,
					Attempt:  reply.Attempt,
					Output:   reduced,
				}, &rep) {
					break
				}
				time.Sleep(5 * time.Millisecond)
			}

		case TaskWait:
			time.Sleep(10 * time.Millisecond)

		case TaskExit:
			return
		}
	}
}

var sampleDocs = []string{
	"raft paxos mapreduce gfs raft",
	"spanner raft etcd kubernetes vllm",
	"sglang vllm mapreduce raft etcd",
	"gfs s3 spark mapreduce raft",
}

func expectedWordCounts(docs []string) map[string]int {
	exp := make(map[string]int)
	for _, d := range docs {
		for k, v := range wordCountMap(d) {
			exp[k] += v
		}
	}
	return exp
}

func assertCountsMatch(t *testing.T, got, want map[string]int) {
	t.Helper()
	if len(got) != len(want) {
		t.Fatalf("word count key mismatch: got=%v want=%v", got, want)
	}
	for k, wv := range want {
		if got[k] != wv {
			t.Fatalf("count mismatch for %q: got=%d want=%d", k, got[k], wv)
		}
	}
}

func TestParallelMapDispatch(t *testing.T) {
	net := simnet.NewNetwork()
	defer net.Close()

	coord := NewCoordinator(sampleDocs, 3, 200*time.Millisecond, net.Tracer())
	net.Register("coord", coord)

	var wg sync.WaitGroup
	for i := 0; i < 3; i++ {
		wg.Add(1)
		wid := fmt.Sprintf("worker-%d", i)
		end := net.Endpoint(wid, "coord")
		go func() {
			defer wg.Done()
			runWorkerLoop(wid, end, coord, false)
		}()
	}
	wg.Wait()

	if !coord.Done() {
		t.Fatalf("expected Coordinator.Done() == true after workers exited")
	}
	assertCountsMatch(t, coord.Results(), expectedWordCounts(sampleDocs))
}

func TestReducePhaseBarrier(t *testing.T) {
	net := simnet.NewNetwork()
	defer net.Close()

	coord := NewCoordinator(sampleDocs[:2], 2, 500*time.Millisecond, net.Tracer())
	net.Register("coord", coord)
	w1 := net.Endpoint("worker-1", "coord")
	w2 := net.Endpoint("worker-2", "coord")

	// Claim both Map tasks without reporting completion yet.
	var r1, r2, r3 RequestTaskReply
	if !w1.Call("Coordinator.RequestTask", &RequestTaskArgs{WorkerID: "worker-1"}, &r1) || r1.Kind != TaskMap {
		t.Fatalf("expected first task to be Map, got %+v", r1)
	}
	if !w2.Call("Coordinator.RequestTask", &RequestTaskArgs{WorkerID: "worker-2"}, &r2) || r2.Kind != TaskMap {
		t.Fatalf("expected second task to be Map, got %+v", r2)
	}

	// While Map tasks are in flight, a 3rd request MUST receive TaskWait (never Reduce or Exit!).
	if !w1.Call("Coordinator.RequestTask", &RequestTaskArgs{WorkerID: "worker-3"}, &r3) {
		t.Fatalf("RPC failed")
	}
	if r3.Kind != TaskWait {
		t.Fatalf("phase barrier violated: expected TaskWait while maps in progress, got %s", r3.Kind)
	}
}

func TestWorkerTimeoutAndCrashRecovery(t *testing.T) {
	net := simnet.NewNetwork()
	defer net.Close()

	coord := NewCoordinator(sampleDocs, 3, 80*time.Millisecond, net.Tracer())
	net.Register("coord", coord)

	// One worker crashes immediately after grabbing a Map task.
	crashEnd := net.Endpoint("worker-crashed", "coord")
	var abandoned RequestTaskReply
	if !crashEnd.Call("Coordinator.RequestTask", &RequestTaskArgs{WorkerID: "worker-crashed"}, &abandoned) {
		t.Fatalf("initial RequestTask failed")
	}
	net.Crash("worker-crashed")

	var wg sync.WaitGroup
	for i := 0; i < 3; i++ {
		wg.Add(1)
		wid := fmt.Sprintf("worker-%d", i)
		end := net.Endpoint(wid, "coord")
		isStraggler := i == 0
		go func() {
			defer wg.Done()
			runWorkerLoop(wid, end, coord, isStraggler)
		}()
	}
	wg.Wait()

	if !coord.Done() {
		t.Fatalf("expected Coordinator to recover timed-out tasks and finish")
	}
	assertCountsMatch(t, coord.Results(), expectedWordCounts(sampleDocs))
}

func TestConcurrentRaceAndPacketLoss(t *testing.T) {
	net := simnet.NewNetwork()
	defer net.Close()
	net.SetDropRate(0.15, 0.10)

	coord := NewCoordinator(sampleDocs, 3, 90*time.Millisecond, net.Tracer())
	net.Register("coord", coord)

	var wg sync.WaitGroup
	for i := 0; i < 5; i++ {
		wg.Add(1)
		wid := fmt.Sprintf("worker-%d", i)
		end := net.Endpoint(wid, "coord")
		go func() {
			defer wg.Done()
			runWorkerLoop(wid, end, coord, i == 1)
		}()
	}
	wg.Wait()

	if !coord.Done() {
		t.Fatalf("expected job completion under 15%% packet loss")
	}
	assertCountsMatch(t, coord.Results(), expectedWordCounts(sampleDocs))
}
