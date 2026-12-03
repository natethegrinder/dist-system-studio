'use client';

import React, { useEffect, useMemo, useState } from 'react';
import {
  Background,
  MarkerType,
  ReactFlow,
  type Edge,
  type Node,
} from '@xyflow/react';
import {
  Pause,
  Play,
  PlusCircle,
  Power,
  RotateCcw,
  Scissors,
  ShieldOff,
  SkipBack,
  SkipForward,
} from 'lucide-react';

type RaftRole = 'Follower' | 'Candidate' | 'Leader';

interface RaftLogEntry {
  index: number;
  term: number;
  cmd: string;
}

interface RaftNodeState {
  id: number;
  name: string;
  alive: boolean;
  role: RaftRole;
  term: number;
  votedFor: number | null;
  votesGranted: number[];
  commitIndex: number;
  timerTick: number;
  timeoutThreshold: number;
  log: RaftLogEntry[];
  kv: Record<string, string>;
}

interface InFlightMsg {
  id: string;
  from: number;
  to: number;
  kind: 'RequestVote' | 'VoteReply' | 'AppendEntries' | 'AppendReply';
  term: number;
  prevIdx: number;
  prevTerm: number;
  entries: RaftLogEntry[];
  leaderCommit: number;
  voteGranted?: boolean;
  aeSuccess?: boolean;
  matchIdx?: number;
  dropped?: boolean;
}

interface LamportRecord {
  tick: number;
  from: number;
  to: number;
  label: string;
  kind: InFlightMsg['kind'];
  dropped: boolean;
}

interface ClusterSnapshot {
  tick: number;
  nodes: RaftNodeState[];
  messages: InFlightMsg[];
  partitioned: boolean; // [n0, n1] | [n2, n3, n4]
  dropNextRpc: boolean;
  cmdSeq: number;
  lamport: LamportRecord[];
  banner: string;
}

function cloneSnap(s: ClusterSnapshot): ClusterSnapshot {
  return JSON.parse(JSON.stringify(s)) as ClusterSnapshot;
}

function createInitialSnapshot(preset?: string): ClusterSnapshot {
  const timeouts = [4, 7, 9, 11, 13];
  const nodes: RaftNodeState[] = [0, 1, 2, 3, 4].map((i) => ({
    id: i,
    name: `n${i}`,
    alive: true,
    role: 'Follower',
    term: 0,
    votedFor: null,
    votesGranted: [],
    commitIndex: 0,
    timerTick: 0,
    timeoutThreshold: timeouts[i],
    log: [{ index: 0, term: 0, cmd: 'sentinel' }],
    kv: {},
  }));

  const snap: ClusterSnapshot = {
    tick: 0,
    nodes,
    messages: [],
    partitioned: preset === 'partition-heal',
    dropNextRpc: false,
    cmdSeq: 1,
    lamport: [],
    banner:
      preset === 'partition-heal'
        ? 'Preset: Asymmetric Network Partition ([n0, n1] | [n2, n3, n4]). Step forward to watch majority quorum elect a leader!'
        : 'Initial state: 5 Followers with staggered timeouts (n0=4t, n1=7t, n2=9t...). Press Play or Step Forward!',
  };

  if (preset === 'replication') {
    // Pre-elect n0 in Term 1 so student can immediately propose commands & inspect log replication.
    snap.nodes[0].role = 'Leader';
    snap.nodes[0].term = 1;
    snap.nodes[0].votedFor = 0;
    for (let i = 1; i < 5; i++) {
      snap.nodes[i].term = 1;
      snap.nodes[i].votedFor = 0;
    }
    snap.banner =
      'Preset: n0 is Leader in Term 1. Click "Submit Client Cmd" or step forward to watch AppendEntries replicate & commit!';
  }
  return snap;
}

function isLinkBlocked(partitioned: boolean, a: number, b: number): boolean {
  if (!partitioned) return false;
  const gA = a <= 1 ? 0 : 1;
  const gB = b <= 1 ? 0 : 1;
  return gA !== gB;
}

function applyKv(log: RaftLogEntry[], commitIdx: number): Record<string, string> {
  const kv: Record<string, string> = {};
  for (let i = 1; i <= commitIdx && i < log.length; i++) {
    const parts = log[i].cmd.split('=');
    if (parts.length === 2) {
      kv[parts[0]] = parts[1];
    }
  }
  return kv;
}

function advanceTick(prev: ClusterSnapshot): ClusterSnapshot {
  const next = cloneSnap(prev);
  next.tick += 1;
  const incoming = next.messages;
  next.messages = [];
  const notes: string[] = [];

  // 1. Deliver in-flight messages from previous tick
  for (const m of incoming) {
    const dst = next.nodes[m.to];
    if (m.dropped || !dst.alive || isLinkBlocked(next.partitioned, m.from, m.to)) {
      next.lamport.push({
        tick: next.tick,
        from: m.from,
        to: m.to,
        label: `${m.kind}(t${m.term})`,
        kind: m.kind,
        dropped: true,
      });
      continue;
    }

    next.lamport.push({
      tick: next.tick,
      from: m.from,
      to: m.to,
      label: `${m.kind}(t${m.term})`,
      kind: m.kind,
      dropped: false,
    });

    if (m.term > dst.term) {
      dst.term = m.term;
      dst.role = 'Follower';
      dst.votedFor = null;
      dst.votesGranted = [];
    }

    if (m.kind === 'RequestVote') {
      const myLast = dst.log[dst.log.length - 1];
      const upToDate =
        m.prevTerm > myLast.term ||
        (m.prevTerm === myLast.term && m.prevIdx >= myLast.index);
      const grant =
        m.term === dst.term &&
        (dst.votedFor === null || dst.votedFor === m.from) &&
        upToDate;
      if (grant) {
        dst.votedFor = m.from;
        dst.timerTick = 0;
      }
      const drop = next.dropNextRpc;
      if (drop) next.dropNextRpc = false;
      next.messages.push({
        id: `m-${next.tick}-${m.to}-${m.from}`,
        from: m.to,
        to: m.from,
        kind: 'VoteReply',
        term: dst.term,
        prevIdx: 0,
        prevTerm: 0,
        entries: [],
        leaderCommit: 0,
        voteGranted: grant,
        dropped: drop,
      });
    } else if (m.kind === 'VoteReply') {
      if (dst.role === 'Candidate' && dst.term === m.term && m.voteGranted) {
        if (!dst.votesGranted.includes(m.from)) {
          dst.votesGranted.push(m.from);
        }
        if (dst.votesGranted.length >= 3) {
          dst.role = 'Leader';
          dst.timerTick = 0;
          notes.push(`n${dst.id} won majority quorum (${dst.votesGranted.length}/5) -> Leader in Term ${dst.term}!`);
        }
      }
    } else if (m.kind === 'AppendEntries') {
      if (m.term < dst.term) {
        next.messages.push({
          id: `m-${next.tick}-${m.to}-${m.from}`,
          from: m.to,
          to: m.from,
          kind: 'AppendReply',
          term: dst.term,
          prevIdx: 0,
          prevTerm: 0,
          entries: [],
          leaderCommit: 0,
          aeSuccess: false,
        });
      } else {
        dst.role = 'Follower';
        dst.timerTick = 0;
        const ok =
          m.prevIdx < dst.log.length && dst.log[m.prevIdx].term === m.prevTerm;
        if (ok) {
          for (const ent of m.entries) {
            if (ent.index < dst.log.length) {
              if (dst.log[ent.index].term !== ent.term) {
                dst.log = dst.log.slice(0, ent.index);
                dst.log.push(ent);
              }
            } else {
              dst.log.push(ent);
            }
          }
          if (m.leaderCommit > dst.commitIndex) {
            dst.commitIndex = Math.min(m.leaderCommit, dst.log.length - 1);
            dst.kv = applyKv(dst.log, dst.commitIndex);
          }
        }
        const drop = next.dropNextRpc;
        if (drop) next.dropNextRpc = false;
        next.messages.push({
          id: `m-${next.tick}-${m.to}-${m.from}`,
          from: m.to,
          to: m.from,
          kind: 'AppendReply',
          term: dst.term,
          prevIdx: 0,
          prevTerm: 0,
          entries: [],
          leaderCommit: 0,
          aeSuccess: ok,
          matchIdx: ok ? dst.log.length - 1 : 0,
          dropped: drop,
        });
      }
    } else if (m.kind === 'AppendReply') {
      if (dst.role === 'Leader' && dst.term === m.term && m.aeSuccess) {
        // Count replicas matching each current-term index
        for (let idx = dst.log.length - 1; idx > dst.commitIndex; idx--) {
          if (dst.log[idx].term !== dst.term) continue;
          let count = 0;
          for (const peer of next.nodes) {
            if (
              peer.alive &&
              peer.log.length > idx &&
              peer.log[idx].term === dst.log[idx].term
            ) {
              count++;
            }
          }
          if (count >= 3) {
            dst.commitIndex = idx;
            dst.kv = applyKv(dst.log, dst.commitIndex);
            notes.push(`Leader n${dst.id} advanced commitIndex -> ${idx} (majority replicated)`);
            break;
          }
        }
      }
    }
  }

  // 2. Advance node timers & generate heartbeats or elections
  for (const node of next.nodes) {
    if (!node.alive) continue;
    node.timerTick += 1;

    if (node.role === 'Leader') {
      if (node.timerTick >= 2) {
        node.timerTick = 0;
        for (const peer of next.nodes) {
          if (peer.id === node.id) continue;
          const prevIdx = Math.min(peer.log.length - 1, node.log.length - 1);
          const prevTerm = node.log[prevIdx].term;
          const entries = node.log.slice(prevIdx + 1);
          const drop = next.dropNextRpc;
          if (drop) next.dropNextRpc = false;
          next.messages.push({
            id: `ae-${next.tick}-${node.id}-${peer.id}`,
            from: node.id,
            to: peer.id,
            kind: 'AppendEntries',
            term: node.term,
            prevIdx,
            prevTerm,
            entries,
            leaderCommit: node.commitIndex,
            dropped: drop,
          });
        }
      }
    } else if (node.timerTick >= node.timeoutThreshold) {
      node.role = 'Candidate';
      node.term += 1;
      node.votedFor = node.id;
      node.votesGranted = [node.id];
      node.timerTick = 0;
      const last = node.log[node.log.length - 1];
      notes.push(`n${node.id} timed out -> Candidate for Term ${node.term}`);

      for (const peer of next.nodes) {
        if (peer.id === node.id) continue;
        const drop = next.dropNextRpc;
        if (drop) next.dropNextRpc = false;
        next.messages.push({
          id: `rv-${next.tick}-${node.id}-${peer.id}`,
          from: node.id,
          to: peer.id,
          kind: 'RequestVote',
          term: node.term,
          prevIdx: last.index,
          prevTerm: last.term,
          entries: [],
          leaderCommit: 0,
          dropped: drop,
        });
      }
    }
  }

  if (next.lamport.length > 18) {
    next.lamport = next.lamport.slice(next.lamport.length - 18);
  }
  next.banner =
    notes.join(' • ') ||
    `Tick ${next.tick}: ${next.messages.length} RPCs in flight across cluster.`;
  return next;
}

const PENTAGON_COORDS = [
  { x: 220, y: 18 },
  { x: 405, y: 115 },
  { x: 340, y: 270 },
  { x: 95, y: 270 },
  { x: 35, y: 115 },
];

export function RaftClusterSimulator({ preset }: { preset?: string }) {
  const [history, setHistory] = useState<ClusterSnapshot[]>(() => [
    createInitialSnapshot(preset),
  ]);
  const [cursor, setCursor] = useState<number>(0);
  const [playing, setPlaying] = useState<boolean>(false);
  const [selectedNodeId, setSelectedNodeId] = useState<number>(0);

  useEffect(() => {
    const fresh = createInitialSnapshot(preset);
    setHistory([fresh]);
    setCursor(0);
    setPlaying(false);
  }, [preset]);

  const current = history[cursor] || history[0];

  useEffect(() => {
    if (!playing) return;
    const id = setInterval(() => {
      setHistory((prevHist) => {
        const base = prevHist[cursor] || prevHist[prevHist.length - 1];
        const nextSnap = advanceTick(base);
        const trimmed = prevHist.slice(0, cursor + 1);
        return [...trimmed, nextSnap];
      });
      setCursor((c) => c + 1);
    }, 850);
    return () => clearInterval(id);
  }, [playing, cursor]);

  const mutateSnapshot = (mutator: (draft: ClusterSnapshot) => void) => {
    const draft = cloneSnap(current);
    mutator(draft);
    const trimmed = history.slice(0, cursor + 1);
    setHistory([...trimmed, draft]);
    setCursor(trimmed.length);
  };

  const stepForward = () => {
    if (cursor < history.length - 1) {
      setCursor(cursor + 1);
      return;
    }
    const nextSnap = advanceTick(current);
    setHistory([...history, nextSnap]);
    setCursor(history.length);
  };

  const stepBack = () => {
    setPlaying(false);
    if (cursor > 0) setCursor(cursor - 1);
  };

  const toggleNodeCrash = (id: number) => {
    mutateSnapshot((draft) => {
      const n = draft.nodes[id];
      n.alive = !n.alive;
      if (!n.alive) {
        n.role = 'Follower';
        draft.banner = `Killed node n${id}! Followers will time out if n${id} was Leader.`;
      } else {
        n.timerTick = 0;
        draft.banner = `Recovered node n${id} (rejoins as Follower at Term ${n.term}).`;
      }
    });
  };

  const submitClientCommand = () => {
    mutateSnapshot((draft) => {
      const leader = draft.nodes.find((n) => n.alive && n.role === 'Leader');
      if (!leader) {
        draft.banner =
          'No active Leader available! Step forward until an election elects a Leader first.';
        return;
      }
      const cmd = `k${draft.cmdSeq}=v${draft.cmdSeq * 10}`;
      draft.cmdSeq += 1;
      leader.log.push({
        index: leader.log.length,
        term: leader.term,
        cmd,
      });
      leader.timerTick = 2; // trigger immediate AppendEntries on next step
      draft.banner = `Appended "${cmd}" to Leader ${leader.name} log (index ${
        leader.log.length - 1
      }, term ${leader.term}). Step forward to replicate!`;
    });
  };

  const rfNodes: Node[] = useMemo(
    () =>
      current.nodes.map((n, idx) => {
        const roleColors = !n.alive
          ? 'border-rose-500/80 bg-rose-950/50 text-rose-200'
          : n.role === 'Leader'
          ? 'border-emerald-400 bg-emerald-950/60 text-emerald-100 shadow-[0_0_20px_rgba(16,185,129,0.25)]'
          : n.role === 'Candidate'
          ? 'border-amber-400 bg-amber-950/60 text-amber-100'
          : 'border-slate-600 bg-[#151b28] text-slate-200';

        return {
          id: n.name,
          position: PENTAGON_COORDS[idx],
          draggable: false,
          data: {
            label: (
              <div
                onClick={() => setSelectedNodeId(n.id)}
                className={`w-28 cursor-pointer rounded-lg border-2 p-2 text-left transition ${roleColors} ${
                  selectedNodeId === n.id ? 'ring-2 ring-ps-accent' : ''
                }`}
              >
                <div className="flex items-center justify-between text-xs font-bold">
                  <span>{n.name}</span>
                  <span className="rounded bg-black/40 px-1.5 py-0.5 font-mono text-[10px]">
                    T{n.term}
                  </span>
                </div>
                <div className="mt-1 text-[11px] font-semibold">
                  {!n.alive ? 'CRASHED' : n.role}
                </div>
                <div className="mt-1 flex items-center justify-between font-mono text-[10px] opacity-80">
                  <span>cmt:{n.commitIndex}</span>
                  <span>log:{n.log.length - 1}</span>
                </div>
              </div>
            ),
          },
          style: { background: 'transparent', border: 'none', padding: 0 },
        };
      }),
    [current.nodes, selectedNodeId]
  );

  const rfEdges: Edge[] = useMemo(
    () =>
      current.messages.slice(0, 14).map((m) => {
        const blocked =
          m.dropped ||
          !current.nodes[m.to].alive ||
          isLinkBlocked(current.partitioned, m.from, m.to);
        const color = blocked
          ? '#f43f5e'
          : m.kind.startsWith('Request') || m.kind.startsWith('Vote')
          ? '#f59e0b'
          : '#22d3ee';
        return {
          id: m.id,
          source: `n${m.from}`,
          target: `n${m.to}`,
          animated: !blocked,
          label: m.kind === 'AppendEntries' ? `AE(${m.entries.length})` : m.kind === 'RequestVote' ? 'RV' : '',
          labelStyle: { fill: '#e2e8f0', fontSize: 9, fontFamily: 'monospace' },
          labelBgStyle: { fill: '#0f172a', fillOpacity: 0.85 },
          style: {
            stroke: color,
            strokeWidth: 1.8,
            strokeDasharray: blocked ? '4 4' : undefined,
          },
          markerEnd: { type: MarkerType.ArrowClosed, color },
        };
      }),
    [current.messages, current.nodes, current.partitioned]
  );

  const selectedNode = current.nodes[selectedNodeId] || current.nodes[0];

  return (
    <div className="flex flex-col gap-4">
      {/* Control Toolbar */}
      <div className="flex flex-wrap items-center justify-between gap-2 rounded-xl border border-ps-border bg-ps-surface p-3">
        <div className="flex flex-wrap items-center gap-2">
          <button
            onClick={() => setPlaying((p) => !p)}
            className="flex items-center gap-1.5 rounded-lg bg-ps-accent px-3 py-1.5 text-xs font-semibold text-white hover:opacity-90"
          >
            {playing ? <Pause className="h-3.5 w-3.5" /> : <Play className="h-3.5 w-3.5" />}
            {playing ? 'Pause' : 'Play'}
          </button>
          <button
            onClick={stepBack}
            disabled={cursor === 0}
            className="flex items-center gap-1 rounded-lg border border-ps-border bg-ps-panel px-2.5 py-1.5 text-xs text-slate-200 hover:border-slate-500 disabled:opacity-40"
          >
            <SkipBack className="h-3.5 w-3.5" /> Step Back
          </button>
          <button
            onClick={stepForward}
            className="flex items-center gap-1 rounded-lg border border-ps-border bg-ps-panel px-2.5 py-1.5 text-xs text-slate-200 hover:border-slate-500"
          >
            Step Forward <SkipForward className="h-3.5 w-3.5" />
          </button>
          <span className="rounded bg-[#0b0e15] px-2.5 py-1 font-mono text-xs text-cyan-300">
            Tick {current.tick} ({cursor + 1}/{history.length})
          </span>
        </div>

        <div className="flex flex-wrap items-center gap-2">
          <button
            onClick={submitClientCommand}
            className="flex items-center gap-1.5 rounded-lg border border-emerald-500/50 bg-emerald-950/40 px-2.5 py-1.5 text-xs font-medium text-emerald-200 hover:bg-emerald-900/50"
          >
            <PlusCircle className="h-3.5 w-3.5" /> Submit Client Cmd
          </button>
          <button
            onClick={() => toggleNodeCrash(selectedNode.id)}
            className="flex items-center gap-1.5 rounded-lg border border-rose-500/50 bg-rose-950/40 px-2.5 py-1.5 text-xs font-medium text-rose-200 hover:bg-rose-900/50"
          >
            <Power className="h-3.5 w-3.5" />
            {selectedNode.alive ? `Kill ${selectedNode.name}` : `Restart ${selectedNode.name}`}
          </button>
          <button
            onClick={() =>
              mutateSnapshot((d) => {
                d.partitioned = !d.partitioned;
                d.banner = d.partitioned
                  ? 'Partition ACTIVE: [n0, n1] isolated from majority [n2, n3, n4]!'
                  : 'Partition HEALED: All 5 nodes can communicate again.';
              })
            }
            className={`flex items-center gap-1.5 rounded-lg border px-2.5 py-1.5 text-xs font-medium ${
              current.partitioned
                ? 'border-amber-400 bg-amber-950/60 text-amber-200'
                : 'border-ps-border bg-ps-panel text-slate-200'
            }`}
          >
            <Scissors className="h-3.5 w-3.5" />
            {current.partitioned ? 'Heal Partition' : 'Toggle Partition [2|3]'}
          </button>
          <button
            onClick={() =>
              mutateSnapshot((d) => {
                d.dropNextRpc = true;
                d.banner = 'Armed: Next outbound RPC packet will be DROPPED!';
              })
            }
            className={`flex items-center gap-1.5 rounded-lg border px-2.5 py-1.5 text-xs font-medium ${
              current.dropNextRpc
                ? 'border-rose-400 bg-rose-950/60 text-rose-200'
                : 'border-ps-border bg-ps-panel text-slate-200'
            }`}
          >
            <ShieldOff className="h-3.5 w-3.5" /> Drop Next RPC
          </button>
          <button
            onClick={() => {
              setPlaying(false);
              setHistory([createInitialSnapshot(preset)]);
              setCursor(0);
            }}
            className="rounded-lg border border-ps-border bg-ps-panel p-1.5 text-slate-300 hover:text-white"
            title="Reset Simulator"
          >
            <RotateCcw className="h-3.5 w-3.5" />
          </button>
        </div>
      </div>

      {/* Status Banner */}
      <div className="rounded-lg border border-ps-border bg-[#101521] px-3.5 py-2 text-xs text-slate-200">
        <span className="mr-2 font-semibold text-ps-accent">Protocol Event:</span>
        {current.banner}
      </div>

      {/* Cluster Topology (React Flow) + Lamport Space-Time Timeline */}
      <div className="grid grid-cols-1 gap-4 xl:grid-cols-12">
        <div className="relative h-[350px] overflow-hidden rounded-xl border border-ps-border bg-[#0b0e15] xl:col-span-6">
          <div className="absolute left-3 top-2.5 z-10 flex items-center gap-2 text-[11px] text-slate-400">
            <span className="font-semibold text-slate-200">
              Interactive Cluster Topology
            </span>
            <span>(click node to select)</span>
            {current.partitioned && (
              <span className="rounded bg-amber-500/20 px-2 py-0.5 font-mono text-amber-300">
                [n0,n1] ✂ [n2,n3,n4]
              </span>
            )}
          </div>
          <ReactFlow
            nodes={rfNodes}
            edges={rfEdges}
            fitView
            nodesDraggable={false}
            nodesConnectable={false}
            panOnDrag={false}
            zoomOnScroll={false}
            proOptions={{ hideAttribution: true }}
          >
            <Background color="#1e293b" gap={20} />
          </ReactFlow>
        </div>

        {/* Synchronized Lamport Space-Time Diagram */}
        <div className="flex h-[350px] flex-col overflow-hidden rounded-xl border border-ps-border bg-[#0b0e15] xl:col-span-6">
          <div className="border-b border-ps-border bg-ps-surface px-3.5 py-2 text-xs font-semibold text-slate-200">
            Lamport Space-Time Message Diagram (Recent RPC Hops)
          </div>
          <div className="flex-1 overflow-auto p-2">
            <svg width={520} height={Math.max(280, current.lamport.length * 22 + 45)} className="font-mono text-[10px]">
              {[0, 1, 2, 3, 4].map((i) => {
                const x = 65 + i * 95;
                return (
                  <g key={i}>
                    <text x={x} y={18} textAnchor="middle" fill="#e2e8f0" fontWeight="bold">
                      n{i}
                    </text>
                    <line
                      x1={x}
                      y1={24}
                      x2={x}
                      y2={Math.max(270, current.lamport.length * 22 + 36)}
                      stroke="#1e293b"
                      strokeDasharray="3 3"
                    />
                  </g>
                );
              })}
              {current.lamport.map((rec, idx) => {
                const y = 38 + idx * 20;
                const x1 = 65 + rec.from * 95;
                const x2 = 65 + rec.to * 95;
                const stroke = rec.dropped
                  ? '#f43f5e'
                  : rec.kind.includes('Vote')
                  ? '#f59e0b'
                  : '#22d3ee';
                return (
                  <g key={`${rec.tick}-${idx}`}>
                    <text x={8} y={y + 3} fill="#64748b">
                      t{rec.tick}
                    </text>
                    <line
                      x1={x1}
                      y1={y - 3}
                      x2={rec.dropped ? x1 + (x2 - x1) * 0.55 : x2}
                      y2={y + 3}
                      stroke={stroke}
                      strokeWidth={1.5}
                      strokeDasharray={rec.dropped ? '3 3' : undefined}
                    />
                    <circle
                      cx={rec.dropped ? x1 + (x2 - x1) * 0.55 : x2}
                      cy={y + 3}
                      r={2.8}
                      fill={stroke}
                    />
                    <text x={(x1 + x2) / 2} y={y - 3} textAnchor="middle" fill={stroke}>
                      {rec.dropped ? `✕ ${rec.label}` : rec.label}
                    </text>
                  </g>
                );
              })}
            </svg>
          </div>
        </div>
      </div>

      {/* Live Node State Inspector Table */}
      <div className="overflow-x-auto rounded-xl border border-ps-border bg-ps-surface">
        <div className="border-b border-ps-border px-4 py-2.5 text-xs font-semibold text-slate-200">
          Live Replicated State Machine Inspector (Click any row to target Fault Controls)
        </div>
        <table className="w-full text-left text-xs">
          <thead className="bg-ps-panel text-slate-300">
            <tr>
              <th className="px-3 py-2">Node</th>
              <th className="px-3 py-2">Role</th>
              <th className="px-3 py-2">Term</th>
              <th className="px-3 py-2">VotedFor</th>
              <th className="px-3 py-2">Election Timer</th>
              <th className="px-3 py-2">CommitIndex</th>
              <th className="px-3 py-2">Raft Log [idx:term:cmd]</th>
              <th className="px-3 py-2">Applied KV Store</th>
            </tr>
          </thead>
          <tbody>
            {current.nodes.map((n) => (
              <tr
                key={n.id}
                onClick={() => setSelectedNodeId(n.id)}
                className={`cursor-pointer border-t border-ps-border/70 transition hover:bg-ps-panel/60 ${
                  selectedNodeId === n.id ? 'bg-ps-panel/80' : ''
                }`}
              >
                <td className="px-3 py-2 font-mono font-bold text-white">{n.name}</td>
                <td className="px-3 py-2">
                  <span
                    className={`rounded px-2 py-0.5 text-[11px] font-semibold ${
                      !n.alive
                        ? 'bg-rose-500/20 text-rose-300'
                        : n.role === 'Leader'
                        ? 'bg-emerald-500/20 text-emerald-300'
                        : n.role === 'Candidate'
                        ? 'bg-amber-500/20 text-amber-300'
                        : 'bg-slate-700/60 text-slate-300'
                    }`}
                  >
                    {!n.alive ? 'Crashed' : n.role}
                  </span>
                </td>
                <td className="px-3 py-2 font-mono text-amber-200">{n.term}</td>
                <td className="px-3 py-2 font-mono text-slate-300">
                  {n.votedFor === null ? '—' : `n${n.votedFor}`}
                </td>
                <td className="px-3 py-2 font-mono text-slate-400">
                  {n.role === 'Leader' ? 'HB every 2t' : `${n.timerTick}/${n.timeoutThreshold}t`}
                </td>
                <td className="px-3 py-2 font-mono text-emerald-300">{n.commitIndex}</td>
                <td className="px-3 py-2 font-mono text-[11px]">
                  <div className="flex flex-wrap gap-1">
                    {n.log.slice(1).length === 0 ? (
                      <span className="text-slate-500">[empty]</span>
                    ) : (
                      n.log.slice(1).map((e) => (
                        <span
                          key={e.index}
                          className={`rounded border px-1.5 py-0.5 ${
                            e.index <= n.commitIndex
                              ? 'border-emerald-500/40 bg-emerald-950/40 text-emerald-200'
                              : 'border-slate-600 bg-slate-800/70 text-slate-300'
                          }`}
                        >
                          #{e.index}:T{e.term}:{e.cmd}
                        </span>
                      ))
                    )}
                  </div>
                </td>
                <td className="px-3 py-2 font-mono text-[11px] text-cyan-200">
                  {Object.keys(n.kv).length === 0
                    ? '{}'
                    : JSON.stringify(n.kv)}
                </td>
              </tr>
            ))}
          </tbody>
        </table>
      </div>
    </div>
  );
}
