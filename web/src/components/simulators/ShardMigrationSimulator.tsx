'use client';

import React, { useEffect, useMemo, useState } from 'react';
import { Background, MarkerType, ReactFlow, type Edge, type Node } from '@xyflow/react';
import {
  ArrowRightLeft,
  Cpu,
  Database,
  MinusCircle,
  Pause,
  Play,
  PlusCircle,
  RotateCcw,
  Send,
  ShieldOff,
  SkipBack,
  SkipForward,
} from 'lucide-react';

type ShardState = 'Serving' | 'Frozen' | 'Pulling' | 'GC';

interface ShardSlot {
  id: number;
  ownerGid: number;
  targetGid: number | null;
  state: ShardState;
  keys: string[];
}

interface ShardSimSnapshot {
  tick: number;
  configNum: number;
  groups: number[];
  shards: ShardSlot[];
  dropNextPull: boolean;
  lastClientMsg: string;
  banner: string;
}

const GROUP_COLORS: Record<number, { hex: string; badge: string }> = {
  101: { hex: '#22d3ee', badge: 'bg-cyan-500/20 text-cyan-300 border-cyan-500/40' },
  102: { hex: '#a855f7', badge: 'bg-purple-500/20 text-purple-300 border-purple-500/40' },
  103: { hex: '#10b981', badge: 'bg-emerald-500/20 text-emerald-300 border-emerald-500/40' },
  104: { hex: '#f59e0b', badge: 'bg-amber-500/20 text-amber-300 border-amber-500/40' },
};

function cloneShardSnap(s: ShardSimSnapshot): ShardSimSnapshot {
  return JSON.parse(JSON.stringify(s)) as ShardSimSnapshot;
}

function makeInitialShardSnap(preset?: string): ShardSimSnapshot {
  const groups = [101, 102];
  const shards: ShardSlot[] = Array.from({ length: 8 }, (_, i) => ({
    id: i,
    ownerGid: i < 4 ? 101 : 102,
    targetGid: null,
    state: 'Serving',
    keys: [`k${i * 10 + 1}`, `k${i * 10 + 2}`],
  }));

  if (preset === 'live-migration' || preset === 'pd-disagg') {
    groups.push(103);
    shards[2].state = 'Frozen';
    shards[2].targetGid = 103;
    shards[6].state = 'Frozen';
    shards[6].targetGid = 103;
    return {
      tick: 0,
      configNum: 2,
      groups,
      shards,
      dropNextPull: false,
      lastClientMsg: 'Ready to test client routing during live handoff.',
      banner:
        preset === 'pd-disagg'
          ? 'P/D Disaggregation Mode: Shards #2 & #6 finished Prefill (Frozen) and are migrating over RDMA to Decode Pool GID-103!'
          : 'Config #2 Active: Group GID-103 joined! Shards #2 and #6 are Frozen on old owners awaiting atomic PullShard.',
    };
  }

  return {
    tick: 0,
    configNum: 1,
    groups,
    shards,
    dropNextPull: false,
    lastClientMsg: 'Click "Route Client Write" to hash a key onto the ring.',
    banner:
      'Config #1: 8 shards balanced across GID-101 and GID-102. Click "Join Replica Group" to trigger live shard migration!',
  };
}

function stepShardSimulation(prev: ShardSimSnapshot): ShardSimSnapshot {
  const next = cloneShardSnap(prev);
  next.tick += 1;
  const events: string[] = [];

  for (const s of next.shards) {
    if (s.state === 'Frozen' && s.targetGid !== null) {
      s.state = 'Pulling';
      events.push(`Shard #${s.id}: ${s.targetGid} initiated PullShard from GID-${s.ownerGid}`);
    } else if (s.state === 'Pulling' && s.targetGid !== null) {
      if (next.dropNextPull) {
        next.dropNextPull = false;
        events.push(
          `Shard #${s.id}: PullShard RPC DROPPED! Outgoing GID-${s.ownerGid} stays fenced; ${s.targetGid} will retry next tick.`
        );
      } else {
        const oldOwner = s.ownerGid;
        s.ownerGid = s.targetGid;
        s.state = 'GC';
        events.push(
          `Shard #${s.id}: Pulled data + dedup map into GID-${s.ownerGid}! Sending GC DeleteShard to GID-${oldOwner}.`
        );
      }
    } else if (s.state === 'GC') {
      s.state = 'Serving';
      s.targetGid = null;
      events.push(`Shard #${s.id}: GC acknowledged — now Serving cleanly on GID-${s.ownerGid}!`);
    }
  }

  next.banner =
    events.join(' • ') ||
    `Tick ${next.tick}: All 8 shards Serving steady-state traffic at Config #${next.configNum}.`;
  return next;
}

export function ShardMigrationSimulator({ preset }: { preset?: string }) {
  const [domainLens, setDomainLens] = useState<'mit-kv' | 'llm-pd'>(
    preset === 'pd-disagg' ? 'llm-pd' : 'mit-kv'
  );
  const [history, setHistory] = useState<ShardSimSnapshot[]>(() => [
    makeInitialShardSnap(preset),
  ]);
  const [cursor, setCursor] = useState<number>(0);
  const [playing, setPlaying] = useState<boolean>(false);
  const [keyCounter, setKeyCounter] = useState<number>(1);

  useEffect(() => {
    setDomainLens(preset === 'pd-disagg' ? 'llm-pd' : 'mit-kv');
    setHistory([makeInitialShardSnap(preset)]);
    setCursor(0);
    setPlaying(false);
  }, [preset]);

  const current = history[cursor] || history[0];

  useEffect(() => {
    if (!playing) return;
    const id = setInterval(() => {
      setHistory((prevHist) => {
        const base = prevHist[cursor] || prevHist[prevHist.length - 1];
        const next = stepShardSimulation(base);
        return [...prevHist.slice(0, cursor + 1), next];
      });
      setCursor((c) => c + 1);
    }, 950);
    return () => clearInterval(id);
  }, [playing, cursor]);

  const mutate = (fn: (draft: ShardSimSnapshot) => void) => {
    const draft = cloneShardSnap(current);
    fn(draft);
    const trimmed = history.slice(0, cursor + 1);
    setHistory([...trimmed, draft]);
    setCursor(trimmed.length);
  };

  const joinGroup = () => {
    mutate((d) => {
      const candidate = [101, 102, 103, 104].find((g) => !d.groups.includes(g));
      if (!candidate) {
        d.banner = 'Maximum 4 replica groups already active on the ring!';
        return;
      }
      d.groups.push(candidate);
      d.groups.sort((a, b) => a - b);
      d.configNum += 1;

      const quota = Math.max(1, Math.floor(8 / d.groups.length));
      let taken = 0;
      for (const s of d.shards) {
        const ownerCount = d.shards.filter(
          (x) => (x.targetGid ?? x.ownerGid) === s.ownerGid
        ).length;
        if (ownerCount > quota && taken < quota) {
          s.state = 'Frozen';
          s.targetGid = candidate;
          taken++;
        }
      }
      d.banner = `Config #${d.configNum}: Joined GID-${candidate}! Rebalanced ${taken} shards -> Frozen for zero-split-brain PullShard.`;
    });
  };

  const leaveGroup = () => {
    mutate((d) => {
      if (d.groups.length <= 1) {
        d.banner = 'Cannot remove the last surviving replica group!';
        return;
      }
      const removed = d.groups[d.groups.length - 1];
      d.groups = d.groups.slice(0, -1);
      d.configNum += 1;
      let idx = 0;
      for (const s of d.shards) {
        const eff = s.targetGid ?? s.ownerGid;
        if (eff === removed) {
          s.state = 'Frozen';
          s.targetGid = d.groups[idx % d.groups.length];
          idx++;
        }
      }
      d.banner = `Config #${d.configNum}: GID-${removed} left! Vacated shards fenced & migrating to surviving groups.`;
    });
  };

  const sendClientWrite = () => {
    const key = domainLens === 'llm-pd' ? `prompt_blk_${keyCounter}` : `user_${keyCounter * 17}`;
    const shardId = (keyCounter * 3) % 8;
    setKeyCounter((c) => c + 1);

    mutate((d) => {
      const slot = d.shards[shardId];
      if (slot.state !== 'Serving') {
        d.lastClientMsg = `Write(${key}) -> Shard #${shardId}: REJECTED with ErrWrongGroup (${slot.state} between GID-${slot.ownerGid} -> GID-${slot.targetGid})! Clerk buffers & retries cleanly.`;
        d.banner = d.lastClientMsg;
      } else {
        slot.keys.push(key);
        d.lastClientMsg = `Write(${key}) -> Shard #${shardId}: COMMITTED on GID-${slot.ownerGid} (Serving @ Config #${d.configNum})!`;
        d.banner = d.lastClientMsg;
      }
    });
  };

  const rfNodes: Node[] = useMemo(() => {
    const routerNode: Node = {
      id: 'router',
      position: { x: 25, y: 120 },
      draggable: false,
      data: {
        label: (
          <div className="w-36 rounded-lg border border-ps-accent bg-ps-panel p-2.5 text-left text-xs text-white shadow">
            <div className="font-bold text-ps-accent">
              {domainLens === 'llm-pd' ? 'Disagg Gateway' : 'Smart KV Clerk'}
            </div>
            <div className="mt-1 font-mono text-[10px] text-slate-300">
              Config #{current.configNum}
            </div>
          </div>
        ),
      },
      style: { background: 'transparent', border: 'none', padding: 0 },
    };

    const gNodes: Node[] = current.groups.map((gid, i) => {
      const owned = current.shards.filter((s) => s.ownerGid === gid);
      const pulling = current.shards.filter((s) => s.targetGid === gid && s.state !== 'Serving');
      const color = GROUP_COLORS[gid] || GROUP_COLORS[101];
      return {
        id: `gid-${gid}`,
        position: { x: 265, y: 20 + i * 78 },
        draggable: false,
        data: {
          label: (
            <div
              className="w-52 rounded-lg border bg-[#141926] p-2 text-left text-xs text-slate-100"
              style={{ borderColor: color.hex }}
            >
              <div className="flex items-center justify-between font-bold">
                <span>
                  {domainLens === 'llm-pd' ? `GPU Pool ${gid}` : `Raft Group GID-${gid}`}
                </span>
                <span className="font-mono text-[10px]" style={{ color: color.hex }}>
                  {owned.length} shards
                </span>
              </div>
              <div className="mt-1 font-mono text-[10px] text-slate-400">
                Active: [{owned.map((s) => `S${s.id}`).join(', ') || 'none'}]
                {pulling.length > 0 && (
                  <span className="ml-1 text-amber-300">
                    • Pulling: [{pulling.map((s) => `S${s.id}`).join(',')}]
                  </span>
                )}
              </div>
            </div>
          ),
        },
        style: { background: 'transparent', border: 'none', padding: 0 },
      };
    });

    return [routerNode, ...gNodes];
  }, [current.groups, current.shards, current.configNum, domainLens]);

  const rfEdges: Edge[] = useMemo(() => {
    const edges: Edge[] = current.groups.map((gid) => ({
      id: `r-${gid}`,
      source: 'router',
      target: `gid-${gid}`,
      style: { stroke: '#475569', strokeWidth: 1.5 },
      markerEnd: { type: MarkerType.ArrowClosed, color: '#475569' },
    }));

    for (const s of current.shards) {
      if (s.targetGid && s.targetGid !== s.ownerGid) {
        edges.push({
          id: `mig-${s.id}`,
          source: `gid-${s.ownerGid}`,
          target: `gid-${s.targetGid}`,
          animated: true,
          label: domainLens === 'llm-pd' ? `RDMA KV S${s.id}` : `PullShard S${s.id}`,
          labelStyle: { fill: '#fde68a', fontSize: 9, fontFamily: 'monospace' },
          labelBgStyle: { fill: '#0f172a' },
          style: { stroke: '#f59e0b', strokeWidth: 2 },
          markerEnd: { type: MarkerType.ArrowClosed, color: '#f59e0b' },
        });
      }
    }
    return edges;
  }, [current.groups, current.shards, domainLens]);

  return (
    <div className="flex flex-col gap-4">
      {/* Toolbar */}
      <div className="flex flex-wrap items-center justify-between gap-2 rounded-xl border border-ps-border bg-ps-surface p-3">
        <div className="flex flex-wrap items-center gap-2">
          <button
            onClick={() => setPlaying((p) => !p)}
            className="flex items-center gap-1.5 rounded-lg bg-ps-accent px-3 py-1.5 text-xs font-semibold text-white"
          >
            {playing ? <Pause className="h-3.5 w-3.5" /> : <Play className="h-3.5 w-3.5" />}
            {playing ? 'Pause' : 'Play'}
          </button>
          <button
            onClick={() => {
              setPlaying(false);
              if (cursor > 0) setCursor(cursor - 1);
            }}
            disabled={cursor === 0}
            className="flex items-center gap-1 rounded-lg border border-ps-border bg-ps-panel px-2.5 py-1.5 text-xs text-slate-200 disabled:opacity-40"
          >
            <SkipBack className="h-3.5 w-3.5" /> Step Back
          </button>
          <button
            onClick={() => {
              if (cursor < history.length - 1) {
                setCursor(cursor + 1);
              } else {
                const next = stepShardSimulation(current);
                setHistory([...history, next]);
                setCursor(history.length);
              }
            }}
            className="flex items-center gap-1 rounded-lg border border-ps-border bg-ps-panel px-2.5 py-1.5 text-xs text-slate-200"
          >
            Step Forward <SkipForward className="h-3.5 w-3.5" />
          </button>

          {/* Architecture Lens Toggle */}
          <button
            onClick={() =>
              setDomainLens((l) => (l === 'mit-kv' ? 'llm-pd' : 'mit-kv'))
            }
            className="flex items-center gap-1.5 rounded-lg border border-pink-500/40 bg-pink-950/30 px-2.5 py-1.5 text-xs font-medium text-pink-200"
          >
            {domainLens === 'mit-kv' ? (
              <>
                <Database className="h-3.5 w-3.5" /> Lens: MIT Sharded KV
              </>
            ) : (
              <>
                <Cpu className="h-3.5 w-3.5" /> Lens: vLLM/SGLang RDMA P/D
              </>
            )}
            <ArrowRightLeft className="h-3 w-3 opacity-75" />
          </button>
        </div>

        <div className="flex flex-wrap items-center gap-2">
          <button
            onClick={sendClientWrite}
            className="flex items-center gap-1.5 rounded-lg border border-cyan-500/40 bg-cyan-950/40 px-2.5 py-1.5 text-xs text-cyan-200"
          >
            <Send className="h-3.5 w-3.5" /> Route Client Write
          </button>
          <button
            onClick={joinGroup}
            className="flex items-center gap-1.5 rounded-lg border border-emerald-500/40 bg-emerald-950/40 px-2.5 py-1.5 text-xs text-emerald-200"
          >
            <PlusCircle className="h-3.5 w-3.5" /> Join Group
          </button>
          <button
            onClick={leaveGroup}
            className="flex items-center gap-1.5 rounded-lg border border-amber-500/40 bg-amber-950/40 px-2.5 py-1.5 text-xs text-amber-200"
          >
            <MinusCircle className="h-3.5 w-3.5" /> Leave Group
          </button>
          <button
            onClick={() =>
              mutate((d) => {
                d.dropNextPull = true;
                d.banner = 'Armed: Next PullShard / RDMA transfer RPC will DROP!';
              })
            }
            className={`flex items-center gap-1 rounded-lg border px-2.5 py-1.5 text-xs ${
              current.dropNextPull
                ? 'border-rose-400 bg-rose-950/50 text-rose-200'
                : 'border-ps-border bg-ps-panel text-slate-200'
            }`}
          >
            <ShieldOff className="h-3.5 w-3.5" /> Drop Pull RPC
          </button>
          <button
            onClick={() => {
              setPlaying(false);
              setHistory([makeInitialShardSnap(preset)]);
              setCursor(0);
            }}
            className="rounded-lg border border-ps-border bg-ps-panel p-1.5 text-slate-300"
          >
            <RotateCcw className="h-3.5 w-3.5" />
          </button>
        </div>
      </div>

      <div className="rounded-lg border border-ps-border bg-[#101521] px-3.5 py-2 text-xs text-slate-200">
        <span className="mr-2 font-semibold text-ps-accent"> Config #{current.configNum}:</span>
        {current.banner}
      </div>

      {/* Consistent Hash Ring SVG + React Flow Migration Topology */}
      <div className="grid grid-cols-1 gap-4 xl:grid-cols-12">
        <div className="flex h-[340px] flex-col items-center justify-center rounded-xl border border-ps-border bg-[#0b0e15] p-3 xl:col-span-5">
          <div className="mb-1 text-xs font-semibold text-slate-200">
            Consistent Hash Ring (8 Logical Shards)
          </div>
          <svg width={280} height={275} className="font-mono text-[10px]">
            <circle
              cx={140}
              cy={138}
              r={96}
              fill="none"
              stroke="#1e293b"
              strokeWidth={10}
            />
            {current.shards.map((s, i) => {
              const angle = (i / 8) * Math.PI * 2 - Math.PI / 2;
              const x = 140 + Math.cos(angle) * 96;
              const y = 138 + Math.sin(angle) * 96;
              const col = (GROUP_COLORS[s.ownerGid] || GROUP_COLORS[101]).hex;
              const migrating = s.state !== 'Serving';
              return (
                <g key={s.id}>
                  <circle
                    cx={x}
                    cy={y}
                    r={21}
                    fill="#0f172a"
                    stroke={migrating ? '#f59e0b' : col}
                    strokeWidth={migrating ? 3 : 2.2}
                    strokeDasharray={migrating ? '3 2' : undefined}
                  />
                  <text
                    x={x}
                    y={y - 2}
                    textAnchor="middle"
                    fill="#f8fafc"
                    fontWeight="bold"
                  >
                    S{s.id}
                  </text>
                  <text x={x} y={y + 10} textAnchor="middle" fill={col} fontSize={9}>
                    G{s.ownerGid}
                  </text>
                </g>
              );
            })}
            <text x={140} y={134} textAnchor="middle" fill="#94a3b8" fontSize={11}>
              Config #{current.configNum}
            </text>
            <text x={140} y={150} textAnchor="middle" fill="#e2e8f0" fontSize={10}>
              {current.groups.length} Active Pools
            </text>
          </svg>
        </div>

        <div className="relative h-[340px] overflow-hidden rounded-xl border border-ps-border bg-[#0b0e15] xl:col-span-7">
          <div className="absolute left-3 top-2.5 z-10 text-xs font-semibold text-slate-200">
            {domainLens === 'llm-pd'
              ? 'Prefill -> Decode GPUDirect RDMA KV Block Transfer'
              : 'Live Shard Routing & PullShard Handoff Graph'}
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
      </div>

      {/* Shard Ownership & Handoff State Table */}
      <div className="overflow-x-auto rounded-xl border border-ps-border bg-ps-surface">
        <table className="w-full text-left text-xs">
          <thead className="bg-ps-panel text-slate-300">
            <tr>
              <th className="px-3 py-2">Shard</th>
              <th className="px-3 py-2">Current Owner</th>
              <th className="px-3 py-2">Migration State</th>
              <th className="px-3 py-2">Target Owner</th>
              <th className="px-3 py-2">
                {domainLens === 'llm-pd' ? 'Cached KV Token Blocks' : 'Stored Keys (+ Dedup Table)'}
              </th>
            </tr>
          </thead>
          <tbody>
            {current.shards.map((s) => {
              const badge = (GROUP_COLORS[s.ownerGid] || GROUP_COLORS[101]).badge;
              return (
                <tr key={s.id} className="border-t border-ps-border/70">
                  <td className="px-3 py-2 font-mono font-bold text-white">Shard #{s.id}</td>
                  <td className="px-3 py-2">
                    <span className={`rounded border px-2 py-0.5 font-mono text-[11px] ${badge}`}>
                      GID-{s.ownerGid}
                    </span>
                  </td>
                  <td className="px-3 py-2">
                    <span
                      className={`rounded px-2 py-0.5 text-[11px] font-semibold ${
                        s.state === 'Serving'
                          ? 'bg-emerald-500/20 text-emerald-300'
                          : 'bg-amber-500/20 text-amber-300'
                      }`}
                    >
                      {s.state}
                    </span>
                  </td>
                  <td className="px-3 py-2 font-mono text-slate-300">
                    {s.targetGid ? `-> GID-${s.targetGid}` : '—'}
                  </td>
                  <td className="px-3 py-2 font-mono text-[11px] text-slate-300">
                    {s.keys.join(', ')}
                  </td>
                </tr>
              );
            })}
          </tbody>
        </table>
      </div>
    </div>
  );
}
