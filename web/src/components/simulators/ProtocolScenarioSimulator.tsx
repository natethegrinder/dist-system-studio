'use client';

import React, { useEffect, useState } from 'react';
import { Pause, Play, RotateCcw, SkipBack, SkipForward, Zap } from 'lucide-react';

interface ScenarioStep {
  title: string;
  from: string;
  to: string;
  rpc: string;
  dropped?: boolean;
  explanation: string;
  nodeStates: Record<string, string>;
}

interface ScenarioDef {
  title: string;
  subtitle: string;
  actors: string[];
  normalSteps: ScenarioStep[];
  faultSteps: ScenarioStep[];
  faultButtonLabel: string;
}

const SCENARIOS: Record<string, ScenarioDef> = {
  mapreduce: {
    title: 'MapReduce Coordinator & Straggler Backup Execution',
    subtitle: 'Observe phase barriers and lease-timeout backup execution (Dean & Ghemawat 2004).',
    actors: ['Coord', 'Worker-A', 'Worker-B', 'GFS-Out'],
    faultButtonLabel: 'Inject Worker-A Straggler Stall',
    normalSteps: [
      {
        title: 'Assign Map #0 & Map #1 in parallel',
        from: 'Coord',
        to: 'Worker-A',
        rpc: 'Assign(Map#0)',
        explanation: 'Coordinator leases Split #0 to Worker-A and Split #1 to Worker-B.',
        nodeStates: { Coord: 'MapPhase (0/2)', 'Worker-A': 'Running Map#0', 'Worker-B': 'Running Map#1', 'GFS-Out': 'Idle' },
      },
      {
        title: 'Map Phase Barrier Active',
        from: 'Worker-B',
        to: 'Coord',
        rpc: 'Report(Map#1) -> OK',
        explanation: 'Worker-B finishes Map#1 and polls for Reduce, receiving TaskWait until Map#0 also finishes!',
        nodeStates: { Coord: 'MapPhase (1/2) [Barrier]', 'Worker-A': 'Running Map#0', 'Worker-B': 'Waiting at Barrier', 'GFS-Out': 'Idle' },
      },
      {
        title: 'Map Phase Complete -> Dispatch Reduce',
        from: 'Worker-A',
        to: 'Coord',
        rpc: 'Report(Map#0) -> Unlock Reduce!',
        explanation: '100% of Map splits are complete; Coordinator unlocks Reduce phase!',
        nodeStates: { Coord: 'ReducePhase (0/1)', 'Worker-A': 'Idle', 'Worker-B': 'Running Reduce#0', 'GFS-Out': 'Idle' },
      },
      {
        title: 'Atomic Rename to GFS Output',
        from: 'Worker-B',
        to: 'GFS-Out',
        rpc: 'AtomicRename(tmp -> mr-out-0)',
        explanation: 'Reduce#0 commits final aggregate atomically; Coordinator signals TaskExit.',
        nodeStates: { Coord: 'Job Complete ✓', 'Worker-A': 'Exited', 'Worker-B': 'Exited', 'GFS-Out': 'mr-out-0 Committed' },
      },
    ],
    faultSteps: [
      {
        title: 'Worker-A Grabs Map#0 Then Stalls (Thermal/NIC Straggler)',
        from: 'Coord',
        to: 'Worker-A',
        rpc: 'Assign(Map#0, attempt=1)',
        explanation: 'Worker-A begins Map#0 while Worker-B rapidly completes Map#1.',
        nodeStates: { Coord: 'MapPhase (1/2)', 'Worker-A': 'STALLED (GC/Disk)', 'Worker-B': 'Completed Map#1', 'GFS-Out': 'Idle' },
      },
      {
        title: 'Coordinator Lease Timeout Fires -> Re-issues Map#0!',
        from: 'Coord',
        to: 'Worker-B',
        rpc: 'Assign(Map#0, attempt=2)',
        explanation: 'StartTime exceeds taskTimeout! Coordinator assigns backup execution of Map#0 to healthy Worker-B.',
        nodeStates: { Coord: 'Lease Expired -> Backup', 'Worker-A': 'STALLED', 'Worker-B': 'Backup Map#0 (#2)', 'GFS-Out': 'Idle' },
      },
      {
        title: 'Worker-B Finishes Backup First; Late Worker-A Ignored!',
        from: 'Worker-A',
        to: 'Coord',
        rpc: 'Late Report(Map#0, #1) -> IGNORED',
        dropped: true,
        explanation: 'Worker-B already committed Map#0! When stalled Worker-A wakes up, Coordinator ignores duplicate report idempotently.',
        nodeStates: { Coord: 'Dedup Guard Active ✓', 'Worker-A': 'Ignored (Stale)', 'Worker-B': 'Running Reduce#0', 'GFS-Out': 'mr-out-0 Committed' },
      },
    ],
  },
  'rpc-dedup': {
    title: 'At-Most-Once RPC Deduplication Table (MIT Lab 2)',
    subtitle: 'Compare dropped RPC reply behavior with and without (ClientID, SeqNum) tracking.',
    actors: ['Clerk-1', 'Network', 'KVServer'],
    faultButtonLabel: 'Drop Append Reply Packet',
    normalSteps: [
      {
        title: 'Clerk Sends Append(key="log", val="A", cid=1, seq=1)',
        from: 'Clerk-1',
        to: 'KVServer',
        rpc: 'Append(seq=1, "A")',
        explanation: 'KVServer sees new seq=1 > 0, applies "A", and caches {seq:1, prev:""}.',
        nodeStates: { 'Clerk-1': 'Waiting seq=1', Network: 'Healthy', KVServer: 'store={log:"A"} dedup=[1->#1]' },
      },
      {
        title: 'Reply Delivered Cleanly',
        from: 'KVServer',
        to: 'Clerk-1',
        rpc: 'Reply(prev="")',
        explanation: 'Clerk receives confirmation and advances to seq=2.',
        nodeStates: { 'Clerk-1': 'Acked seq=1', Network: 'Healthy', KVServer: 'store={log:"A"} dedup=[1->#1]' },
      },
    ],
    faultSteps: [
      {
        title: '1. KVServer Applies Append("A") at seq=1',
        from: 'Clerk-1',
        to: 'KVServer',
        rpc: 'Append(cid=1, seq=1, "A")',
        explanation: 'Server mutates state to "A" and records lastApplied[1] = {seq:1, prev:""}.',
        nodeStates: { 'Clerk-1': 'In-Flight seq=1', Network: 'Lossy', KVServer: 'store={log:"A"} dedup=[1->#1]' },
      },
      {
        title: '2. Network DROPS the Reply Packet!',
        from: 'KVServer',
        to: 'Clerk-1',
        rpc: 'Reply LOST IN TRANSIT',
        dropped: true,
        explanation: 'Server already mutated state, but Clerk-1 times out seeing ok=false!',
        nodeStates: { 'Clerk-1': 'Timeout! Retrying seq=1', Network: '✕ Dropped Reply', KVServer: 'store={log:"A"} dedup=[1->#1]' },
      },
      {
        title: '3. Clerk Retries Same (cid=1, seq=1) -> Deduplicated!',
        from: 'Clerk-1',
        to: 'KVServer',
        rpc: 'Retry Append(cid=1, seq=1, "A")',
        explanation: 'KVServer detects seq=1 == lastApplied[1].seq! Skips mutation (preventing "AA"!) and returns cached prev="".',
        nodeStates: { 'Clerk-1': 'Received Cached OK ✓', Network: 'Recovered', KVServer: 'store={log:"A"} (Exact-Once!)' },
      },
    ],
  },
  'gfs-lease': {
    title: 'GFS Control/Data Separation & Pipelined RecordAppend',
    subtitle: 'Metadata lookup hits Master once; 64MB payload pipelines directly across Chunkservers.',
    actors: ['Client', 'GFS-Master', 'Primary-CS1', 'Sec-CS2'],
    faultButtonLabel: 'Simulate Secondary Write Failure & Retry',
    normalSteps: [
      {
        title: '1. Metadata Lookup (Control Plane)',
        from: 'Client',
        to: 'GFS-Master',
        rpc: 'GetChunkLocations(f, 0)',
        explanation: 'Master returns Primary CS1 (60s lease) + Secondary CS2. Client caches this out-of-band.',
        nodeStates: { Client: 'Cached Locations', 'GFS-Master': 'Lease->CS1 (60s)', 'Primary-CS1': 'Primary', 'Sec-CS2': 'Secondary' },
      },
      {
        title: '2. Pipelined Data Push (Data Plane)',
        from: 'Client',
        to: 'Primary-CS1',
        rpc: 'PushData(16MB) -> CS1 -> CS2',
        explanation: 'Bulk bytes stream Client -> CS1 -> CS2 into LRU memory buffers without touching Master!',
        nodeStates: { Client: 'Data Buffered', 'GFS-Master': 'Off Hot Path', 'Primary-CS1': 'Buf: 16MB', 'Sec-CS2': 'Buf: 16MB' },
      },
      {
        title: '3. Primary Assigns Offset & Forwards Order',
        from: 'Primary-CS1',
        to: 'Sec-CS2',
        rpc: 'ApplyWrite(offset=4096)',
        explanation: 'Primary picks deterministic byte offset 4096 and instructs Secondary CS2 to apply at that exact offset.',
        nodeStates: { Client: 'Write Committed ✓', 'GFS-Master': 'Idle', 'Primary-CS1': '@4096 Committed', 'Sec-CS2': '@4096 Committed' },
      },
    ],
    faultSteps: [
      {
        title: '1. Secondary CS2 Fails Mid-Append!',
        from: 'Primary-CS1',
        to: 'Sec-CS2',
        rpc: 'ApplyWrite(offset=4096) -> DISK ERR',
        dropped: true,
        explanation: 'CS1 wrote offset 4096 locally, but CS2 failed! Primary returns error to Client.',
        nodeStates: { Client: 'Retrying RecordAppend', 'GFS-Master': 'Idle', 'Primary-CS1': '@4096=[RecA]', 'Sec-CS2': '@4096=[unwritten]' },
      },
      {
        title: '2. At-Least-Once Append at New Offset 8192',
        from: 'Client',
        to: 'Primary-CS1',
        rpc: 'Retry RecordAppend -> offset=8192',
        explanation: 'Primary pads gap & appends at offset 8192 across all replicas: CS1 has duplicate RecA (relaxed consistency!).',
        nodeStates: { Client: 'Defined @8192 ✓', 'GFS-Master': 'Idle', 'Primary-CS1': '@4096=RecA, @8192=RecA', 'Sec-CS2': '@4096=pad, @8192=RecA' },
      },
    ],
  },
  consistency: {
    title: 'Linearizability vs. Stale Follower Reads',
    subtitle: 'See why reading from an unsynchronized replica violates real-time ordering.',
    actors: ['Client-1', 'Leader', 'Follower-Stale', 'Client-2'],
    faultButtonLabel: 'Trigger Stale Follower Anomaly',
    normalSteps: [
      {
        title: 'Client-1 Commits Write(x=1) via Quorum',
        from: 'Client-1',
        to: 'Leader',
        rpc: 'Put(x=1) -> Quorum OK',
        explanation: 'Write x=1 is linearizably committed at Leader.',
        nodeStates: { 'Client-1': 'Put(x=1) Done', Leader: 'x=1 (cmt=1)', 'Follower-Stale': 'x=1 (cmt=1)', 'Client-2': 'Idle' },
      },
      {
        title: 'Client-2 Reads via ReadIndex -> x=1',
        from: 'Client-2',
        to: 'Leader',
        rpc: 'Get(x) [ReadIndex] -> 1',
        explanation: 'Real-time order respected: Client-2 started after Client-1 finished and sees x=1.',
        nodeStates: { 'Client-1': 'Done', Leader: 'x=1', 'Follower-Stale': 'x=1', 'Client-2': 'Observed x=1 ✓' },
      },
    ],
    faultSteps: [
      {
        title: '1. Leader Commits x=1 (Async Lag to Follower-Stale)',
        from: 'Client-1',
        to: 'Leader',
        rpc: 'Put(x=1) -> OK (Follower lagging)',
        explanation: 'Quorum committed with another follower; Follower-Stale still holds x=0.',
        nodeStates: { 'Client-1': 'Saw x=1 Committed', Leader: 'x=1', 'Follower-Stale': 'STALE x=0!', 'Client-2': 'Starting Read...' },
      },
      {
        title: '2. VIOLATION: Client-2 Reads x=0 After x=1 Completed!',
        from: 'Client-2',
        to: 'Follower-Stale',
        rpc: 'LocalRead(x) -> 0 (STALE!)',
        dropped: true,
        explanation: 'Linearizability broken! ZooKeeper prevents backward time-travel per session via zxid tags; etcd uses ReadIndex.',
        nodeStates: { 'Client-1': 'Done @t1', Leader: 'x=1', 'Follower-Stale': 'Served Stale 0', 'Client-2': 'Anomaly Detected!' },
      },
    ],
  },
  'memcached-lease': {
    title: 'Facebook Memcached 64-Bit Leases & Stale-Set Guard',
    subtitle: 'Prevent slow readers from poisoning the cache after a concurrent DB update.',
    actors: ['Reader-A', 'Memcached', 'MySQL-DB', 'Writer-B'],
    faultButtonLabel: 'Run Lease Token Protection',
    normalSteps: [
      {
        title: '1. Reader-A Misses & Fetches Old v1 from DB',
        from: 'Reader-A',
        to: 'Memcached',
        rpc: 'Get(k) -> MISS (no lease)',
        explanation: 'Without leases: Reader-A queries DB (gets v1) and pauses in GC.',
        nodeStates: { 'Reader-A': 'Paused holding v1', Memcached: 'Empty', 'MySQL-DB': 'k=v1', 'Writer-B': 'Updating k=v2' },
      },
      {
        title: '2. Writer-B Updates DB=v2 & Invalidates Cache',
        from: 'Writer-B',
        to: 'Memcached',
        rpc: 'Delete(k)',
        explanation: 'DB now holds v2 and cache was invalidated—but Reader-A is still in flight!',
        nodeStates: { 'Reader-A': 'Waking up with v1', Memcached: 'Deleted', 'MySQL-DB': 'k=v2', 'Writer-B': 'Done' },
      },
      {
        title: '3. BUG: Reader-A Blindly Sets Stale v1 Forever!',
        from: 'Reader-A',
        to: 'Memcached',
        rpc: 'Set(k, v1) -> CACHE POISONED!',
        dropped: true,
        explanation: 'Without lease validation, Memcached serves stale v1 until TTL expiry!',
        nodeStates: { 'Reader-A': 'Wrote Stale v1', Memcached: 'POISONED k=v1!', 'MySQL-DB': 'k=v2', 'Writer-B': 'Done' },
      },
    ],
    faultSteps: [
      {
        title: '1. Miss Grants Lease Token #501 to Reader-A',
        from: 'Memcached',
        to: 'Reader-A',
        rpc: 'MISS + LeaseToken=#501',
        explanation: 'Memcached records activeLease[k] = #501 and suppresses thundering-herd misses for 10ms.',
        nodeStates: { 'Reader-A': 'Holds Lease #501 (v1)', Memcached: 'Lease[k]=#501', 'MySQL-DB': 'k=v1', 'Writer-B': 'Idle' },
      },
      {
        title: '2. Writer-B Updates DB=v2 & Delete(k) Revokes Lease #501!',
        from: 'Writer-B',
        to: 'Memcached',
        rpc: 'Delete(k) -> Revoke #501',
        explanation: 'Invalidate wipes both cached value AND activeLease[k]!',
        nodeStates: { 'Reader-A': 'Waking up with #501', Memcached: 'Lease[k]=REVOKED', 'MySQL-DB': 'k=v2', 'Writer-B': 'Committed v2' },
      },
      {
        title: '3. SetWithLease(v1, #501) Cleanly Rejected!',
        from: 'Reader-A',
        to: 'Memcached',
        rpc: 'SetWithLease(v1, #501) -> REJECTED',
        explanation: 'Stale v1 is blocked! Next reader gets Lease #502 and caches fresh v2.',
        nodeStates: { 'Reader-A': 'Stale Set Blocked ✓', Memcached: 'Coherent (awaits v2)', 'MySQL-DB': 'k=v2', 'Writer-B': 'Done' },
      },
    ],
  },
  'prefix-router': {
    title: 'SGLang RadixAttention & vLLM Prefix-Aware Router',
    subtitle: 'Balance KV-cache prefix hit savings against GPU queue-depth saturation.',
    actors: ['Client-Gateway', 'Prefix-Router', 'GPU-0 (Warm)', 'GPU-1 (Idle)'],
    faultButtonLabel: 'Simulate Hot-Prefix Burst Spillover',
    normalSteps: [
      {
        title: '1. GPU-0 Publishes Radix Prefix [sys_v1, rag_doc_A]',
        from: 'GPU-0 (Warm)',
        to: 'Prefix-Router',
        rpc: 'Heartbeat(q=1, prefix=[sys_v1,rag_doc_A])',
        explanation: 'Router updates its eventually consistent Radix tree without blocking GPU-0.',
        nodeStates: { 'Client-Gateway': 'Ready', 'Prefix-Router': 'Tree->GPU-0', 'GPU-0 (Warm)': 'KV:[sys,docA] q=1', 'GPU-1 (Idle)': 'KV:[] q=0' },
      },
      {
        title: '2. Request Matching 2 Blocks Routes to Warm GPU-0!',
        from: 'Prefix-Router',
        to: 'GPU-0 (Warm)',
        rpc: 'Dispatch(score=+14 -> Skip 4k Prefill!)',
        explanation: 'GPU-0 score = 2*10 - 1*6 = +14 vs GPU-1 score = 0. TTFT drops from 380ms to 35ms!',
        nodeStates: { 'Client-Gateway': 'TTFT=35ms ⚡', 'Prefix-Router': 'Hit Ratio 100%', 'GPU-0 (Warm)': 'Radix HIT! q=2', 'GPU-1 (Idle)': 'KV:[] q=0' },
      },
    ],
    faultSteps: [
      {
        title: '1. Burst Saturates GPU-0 Queue (q=8)',
        from: 'GPU-0 (Warm)',
        to: 'Prefix-Router',
        rpc: 'State: q=8 (HBM 94% Full!)',
        explanation: 'GPU-0 holds the cached prefix (+20) but has 8 queued requests (-48) => Score = -28!',
        nodeStates: { 'Client-Gateway': 'Burst 50 req/s', 'Prefix-Router': 'GPU-0:-28 vs GPU-1:0', 'GPU-0 (Warm)': 'Saturated q=8', 'GPU-1 (Idle)': 'Idle q=0' },
      },
      {
        title: '2. Load Penalty Spills Request to Idle GPU-1 + Optimistic Insert!',
        from: 'Prefix-Router',
        to: 'GPU-1 (Idle)',
        rpc: 'Spillover Route -> Warm 2nd Replica!',
        explanation: 'Router spills to GPU-1 (score 0 > -28) and optimistically records prefix on GPU-1 so both GPUs now serve the hot prefix in parallel!',
        nodeStates: { 'Client-Gateway': 'No Queue Stall ✓', 'Prefix-Router': '2 Warm Replicas', 'GPU-0 (Warm)': 'Draining q=7', 'GPU-1 (Idle)': 'Warming [sys,docA] q=1' },
      },
    ],
  },
  'llm-router': {
    title: 'Capstone Architecture Simulator: Disaggregated LLM Serving Layer',
    subtitle: 'End-to-end trace across Prefix Router, Prefill Pool, RDMA KV Fabric, and Decode Pool.',
    actors: ['Prefix-Router', 'Prefill-GPU', 'RDMA-Fabric', 'Decode-GPU'],
    faultButtonLabel: 'Inject Decode Worker Crash & Retry',
    normalSteps: [
      {
        title: '1. Prefix Router Selects Warmest Prefill Worker',
        from: 'Prefix-Router',
        to: 'Prefill-GPU',
        rpc: 'Prefill(req#9, matched=65%)',
        explanation: 'Prefill-GPU reuses 65% cached Radix blocks and computes remaining 35% prompt tokens.',
        nodeStates: { 'Prefix-Router': 'Dispatched #9', 'Prefill-GPU': 'Chunked Prefill', 'RDMA-Fabric': 'Idle', 'Decode-GPU': 'Batch=24' },
      },
      {
        title: '2. One-Sided GPUDirect RDMA KV Block Pull',
        from: 'Prefill-GPU',
        to: 'Decode-GPU',
        rpc: 'RDMA Write KV Blocks (3.2ms)',
        explanation: 'KV blocks stream over 400Gbps RoCE bypassing CPUs; Prefill frees HBM immediately.',
        nodeStates: { 'Prefix-Router': 'Streaming SSE', 'Prefill-GPU': 'HBM Freed ✓', 'RDMA-Fabric': '38 GB/s Active', 'Decode-GPU': 'Decoding #9 (8ms/tok)' },
      },
    ],
    faultSteps: [
      {
        title: '1. Decode Worker Crashes Mid-Generation!',
        from: 'Prefix-Router',
        to: 'Decode-GPU',
        rpc: 'Stream Reset / Heartbeat Lost',
        dropped: true,
        explanation: 'Unlike Raft DBs, ephemeral KV activations are not disk-logged—gateway circuit-breaker trips in 50ms.',
        nodeStates: { 'Prefix-Router': 'Failover Triggered', 'Prefill-GPU': 'Healthy', 'RDMA-Fabric': 'Lease Revoked', 'Decode-GPU': 'CRASHED' },
      },
      {
        title: '2. Stateless Prefix Re-Route Resumes from Prompt + Partial Tokens',
        from: 'Prefix-Router',
        to: 'Prefill-GPU',
        rpc: 'Retry(prompt + generated_prefix)',
        explanation: 'Router sends prompt + already-emitted tokens to healthy replica, hitting Radix cache and resuming seamlessly!',
        nodeStates: { 'Prefix-Router': 'Recovered Stream ✓', 'Prefill-GPU': 'Radix Hit + Resume', 'RDMA-Fabric': 'Healthy', 'Decode-GPU': 'Evicted from Ring' },
      },
    ],
  },
};

export function ProtocolScenarioSimulator({ preset }: { preset?: string }) {
  const key = preset && SCENARIOS[preset] ? preset : 'mapreduce';
  const scenario = SCENARIOS[key];

  const [faultMode, setFaultMode] = useState<boolean>(false);
  const [stepIdx, setStepIdx] = useState<number>(0);
  const [playing, setPlaying] = useState<boolean>(false);

  const steps = faultMode ? scenario.faultSteps : scenario.normalSteps;

  useEffect(() => {
    setFaultMode(false);
    setStepIdx(0);
    setPlaying(false);
  }, [key]);

  useEffect(() => {
    if (!playing) return;
    const id = setInterval(() => {
      setStepIdx((s) => {
        if (s >= steps.length - 1) {
          setPlaying(false);
          return s;
        }
        return s + 1;
      });
    }, 1200);
    return () => clearInterval(id);
  }, [playing, steps.length]);

  const currentStep = steps[Math.min(stepIdx, steps.length - 1)];
  const colW = Math.floor(620 / scenario.actors.length);

  return (
    <div className="flex flex-col gap-4">
      <div className="flex flex-wrap items-center justify-between gap-2 rounded-xl border border-ps-border bg-ps-surface p-3">
        <div>
          <div className="text-sm font-bold text-white">{scenario.title}</div>
          <div className="text-xs text-slate-400">{scenario.subtitle}</div>
        </div>
        <div className="flex flex-wrap items-center gap-2">
          <button
            onClick={() => setPlaying((p) => !p)}
            className="flex items-center gap-1.5 rounded-lg bg-ps-accent px-3 py-1.5 text-xs font-semibold text-white"
          >
            {playing ? <Pause className="h-3.5 w-3.5" /> : <Play className="h-3.5 w-3.5" />}
            {playing ? 'Pause' : 'Play'}
          </button>
          <button
            onClick={() => setStepIdx((s) => Math.max(0, s - 1))}
            disabled={stepIdx === 0}
            className="flex items-center gap-1 rounded-lg border border-ps-border bg-ps-panel px-2.5 py-1.5 text-xs text-slate-200 disabled:opacity-40"
          >
            <SkipBack className="h-3.5 w-3.5" /> Step Back
          </button>
          <button
            onClick={() => setStepIdx((s) => Math.min(steps.length - 1, s + 1))}
            disabled={stepIdx >= steps.length - 1}
            className="flex items-center gap-1 rounded-lg border border-ps-border bg-ps-panel px-2.5 py-1.5 text-xs text-slate-200 disabled:opacity-40"
          >
            Step Forward <SkipForward className="h-3.5 w-3.5" />
          </button>
          <button
            onClick={() => {
              setFaultMode((f) => !f);
              setStepIdx(0);
              setPlaying(false);
            }}
            className={`flex items-center gap-1.5 rounded-lg border px-3 py-1.5 text-xs font-semibold ${
              faultMode
                ? 'border-amber-400 bg-amber-950/60 text-amber-200'
                : 'border-rose-500/50 bg-rose-950/30 text-rose-200'
            }`}
          >
            <Zap className="h-3.5 w-3.5" />
            {faultMode ? 'Showing Fault/Defense Path (Reset)' : scenario.faultButtonLabel}
          </button>
          <button
            onClick={() => {
              setStepIdx(0);
              setPlaying(false);
            }}
            className="rounded-lg border border-ps-border bg-ps-panel p-1.5 text-slate-300"
          >
            <RotateCcw className="h-3.5 w-3.5" />
          </button>
        </div>
      </div>

      <div className="rounded-lg border border-ps-border bg-[#101521] p-3.5 text-xs">
        <div className="font-semibold text-amber-300">
          Step {stepIdx + 1} of {steps.length}: {currentStep.title}
        </div>
        <div className="mt-1 text-slate-200">{currentStep.explanation}</div>
      </div>

      {/* Space-Time SVG */}
      <div className="overflow-x-auto rounded-xl border border-ps-border bg-[#0b0e15] p-4">
        <svg width={680} height={220} className="mx-auto font-mono text-[11px]">
          {scenario.actors.map((actor, idx) => {
            const x = 60 + idx * colW + colW / 2;
            return (
              <g key={actor}>
                <rect
                  x={x - 58}
                  y={8}
                  width={116}
                  height={26}
                  rx={6}
                  fill="#1a2030"
                  stroke="#334155"
                />
                <text x={x} y={25} textAnchor="middle" fill="#f8fafc" fontWeight="bold">
                  {actor}
                </text>
                <line
                  x1={x}
                  y1={36}
                  x2={x}
                  y2={205}
                  stroke="#1e293b"
                  strokeWidth={2}
                  strokeDasharray="4 4"
                />
              </g>
            );
          })}

          {steps.slice(0, stepIdx + 1).map((st, i) => {
            const i1 = scenario.actors.indexOf(st.from);
            const i2 = scenario.actors.indexOf(st.to);
            const x1 = 60 + Math.max(0, i1) * colW + colW / 2;
            const x2 = 60 + Math.max(0, i2) * colW + colW / 2;
            const y = 62 + i * 42;
            const color = st.dropped ? '#f43f5e' : '#22d3ee';
            return (
              <g key={st.title}>
                <line
                  x1={x1}
                  y1={y - 5}
                  x2={st.dropped ? x1 + (x2 - x1) * 0.65 : x2}
                  y2={y + 6}
                  stroke={color}
                  strokeWidth={2}
                  strokeDasharray={st.dropped ? '5 3' : undefined}
                />
                <circle
                  cx={st.dropped ? x1 + (x2 - x1) * 0.65 : x2}
                  cy={y + 6}
                  r={4}
                  fill={color}
                />
                <text x={(x1 + x2) / 2} y={y - 7} textAnchor="middle" fill={color} fontWeight="600">
                  {st.rpc}
                </text>
              </g>
            );
          })}
        </svg>
      </div>

      {/* Live Actor State Cards */}
      <div className="grid grid-cols-2 gap-3 md:grid-cols-4">
        {scenario.actors.map((actor) => (
          <div
            key={actor}
            className="rounded-xl border border-ps-border bg-ps-surface p-3"
          >
            <div className="font-mono text-xs font-bold text-slate-300">{actor}</div>
            <div className="mt-1.5 font-mono text-xs text-cyan-200">
              {currentStep.nodeStates[actor] || 'Active'}
            </div>
          </div>
        ))}
      </div>
    </div>
  );
}
