package minilab

import (
	"fmt"
	"strings"
	"sync"
	"testing"

	"distsys.studio/curriculum/pkg/simnet"
)

func TestKVBasicPutAppendGet(t *testing.T) {
	net := simnet.NewNetwork()
	defer net.Close()

	kv := NewKVServer("kv-0", net.Tracer())
	net.Register("kv-0", kv)

	ck := NewClerk(net.Endpoint("client-1", "kv-0"))
	ck.Put("framework", "vLLM")
	if got := ck.Get("framework"); got != "vLLM" {
		t.Fatalf("expected vLLM, got %q", got)
	}

	prev := ck.Append("framework", "+SGLang")
	if prev != "vLLM" {
		t.Fatalf("expected Append PrevValue=vLLM, got %q", prev)
	}
	if got := ck.Get("framework"); got != "vLLM+SGLang" {
		t.Fatalf("expected vLLM+SGLang, got %q", got)
	}
}

func TestAtMostOnceUnderDroppedReplies(t *testing.T) {
	net := simnet.NewNetwork()
	defer net.Close()
	// High reply drop rate forces server handlers to run BEFORE replies drop!
	net.SetDropRate(0.15, 0.40)

	kv := NewKVServer("kv-0", net.Tracer())
	net.Register("kv-0", kv)

	ck := NewClerk(net.Endpoint("client-1", "kv-0"))
	ck.Put("log", "")

	var want strings.Builder
	for i := 0; i < 25; i++ {
		token := fmt.Sprintf("[%d]", i)
		prev := ck.Append("log", token)
		if prev != want.String() {
			t.Fatalf("step %d: duplicate or lost append! PrevValue got=%q want=%q", i, prev, want.String())
		}
		want.WriteString(token)
	}

	if got := ck.Get("log"); got != want.String() {
		t.Fatalf("final value mismatch: got=%q want=%q", got, want.String())
	}
}

func TestConcurrentLinearizability(t *testing.T) {
	net := simnet.NewNetwork()
	defer net.Close()
	net.SetDropRate(0.20, 0.25)

	kv := NewKVServer("kv-0", net.Tracer())
	net.Register("kv-0", kv)

	const numClients = 6
	const opsPerClient = 15

	var (
		wg       sync.WaitGroup
		seenMu   sync.Mutex
		seenPrev = make(map[string]bool)
	)

	for c := 0; c < numClients; c++ {
		wg.Add(1)
		cid := c
		ck := NewClerk(net.Endpoint(fmt.Sprintf("cli-%d", cid), "kv-0"))
		go func() {
			defer wg.Done()
			for j := 0; j < opsPerClient; j++ {
				tok := fmt.Sprintf("<%d:%d>", cid, j)
				prev := ck.Append("shared", tok)
				seenMu.Lock()
				if seenPrev[prev] {
					t.Errorf("linearizability violation: two Appends observed identical PrevValue %q", prev)
				}
				seenPrev[prev] = true
				seenMu.Unlock()
			}
		}()
	}
	wg.Wait()

	// Reliable final read check: every single token must appear exactly once.
	net.SetDropRate(0, 0)
	verifier := NewClerk(net.Endpoint("verifier", "kv-0"))
	finalVal := verifier.Get("shared")

	for c := 0; c < numClients; c++ {
		for j := 0; j < opsPerClient; j++ {
			tok := fmt.Sprintf("<%d:%d>", c, j)
			if cnt := strings.Count(finalVal, tok); cnt != 1 {
				t.Fatalf("token %s appeared %d times (expected 1) in %q", tok, cnt, finalVal)
			}
		}
	}
}

func TestDedupTableMemoryBound(t *testing.T) {
	net := simnet.NewNetwork()
	defer net.Close()

	kv := NewKVServer("kv-0", net.Tracer())
	net.Register("kv-0", kv)

	c1 := NewClerk(net.Endpoint("c1", "kv-0"))
	c2 := NewClerk(net.Endpoint("c2", "kv-0"))

	for i := 0; i < 40; i++ {
		c1.Append("k", "a")
		c2.Append("k", "b")
	}

	if sz := kv.DedupTableSize(); sz != 2 {
		t.Fatalf("expected DedupTableSize == 2 (one record per client), got %d", sz)
	}
}
