'use client';

import React, { useMemo, useState } from 'react';
import type { TraceEvent } from '@/types/studio';
import { Activity, Filter, RotateCcw, SkipBack, SkipForward } from 'lucide-react';

interface Props {
  events: TraceEvent[];
}

export function SpaceTimeTraceViewer({ events }: Props) {
  const [maxSeqIdx, setMaxSeqIdx] = useState<number | null>(null);
  const [selectedSeq, setSelectedSeq] = useState<number | null>(null);
  const [hideHeartbeats, setHideHeartbeats] = useState<boolean>(false);

  const filtered = useMemo(() => {
    if (!hideHeartbeats) return events;
    return events.filter(
      (e) =>
        !(
          (e.rpc && e.rpc.includes('Heartbeat')) ||
          (e.summary && e.summary.includes('n=0'))
        )
    );
  }, [events, hideHeartbeats]);

  const effectiveIdx =
    maxSeqIdx === null || maxSeqIdx >= filtered.length
      ? filtered.length
      : Math.max(1, maxSeqIdx);

  const visibleEvents = useMemo(
    () => filtered.slice(0, effectiveIdx),
    [filtered, effectiveIdx]
  );

  const nodes = useMemo(() => {
    const set = new Set<string>();
    for (const ev of filtered) {
      if (ev.src) set.add(ev.src);
      if (ev.dst) set.add(ev.dst);
    }
    return Array.from(set).sort((a, b) => a.localeCompare(b));
  }, [filtered]);

  const selectedEvent = useMemo(
    () => filtered.find((e) => e.seq === selectedSeq) || visibleEvents[visibleEvents.length - 1] || null,
    [filtered, selectedSeq, visibleEvents]
  );

  if (events.length === 0) {
    return (
      <div className="flex h-full flex-col items-center justify-center p-8 text-center text-slate-400">
        <Activity className="mb-3 h-8 w-8 text-slate-500" />
        <p className="text-sm font-medium text-slate-300">
          No Visual Trace Events Recorded Yet
        </p>
        <p className="mt-1 max-w-md text-xs text-slate-400">
          Click <span className="font-semibold text-ps-accent">Run Tests</span> or{' '}
          <span className="font-semibold text-amber-300">Run with -race</span> above to
          execute your Go mini-lab and stream real-time{' '}
          <code className="text-pink-300">TRACE_EVENT</code> messages onto a Lamport
          Space-Time diagram.
        </p>
      </div>
    );
  }

  const colWidth = Math.max(125, Math.min(180, Math.floor(760 / Math.max(nodes.length, 1))));
  const leftPad = 76;
  const topPad = 44;
  const rowHeight = 28;
  const svgWidth = Math.max(640, leftPad + nodes.length * colWidth + 40);
  const svgHeight = topPad + visibleEvents.length * rowHeight + 36;

  const nodeX = (name?: string) => {
    const idx = name ? nodes.indexOf(name) : -1;
    return idx >= 0 ? leftPad + idx * colWidth + colWidth / 2 : leftPad;
  };

  return (
    <div className="flex h-full flex-col bg-[#0b0e15]">
      {/* Scrubber & Filter Toolbar */}
      <div className="flex flex-wrap items-center justify-between gap-3 border-b border-ps-border bg-ps-surface px-3 py-2 text-xs">
        <div className="flex items-center gap-2">
          <button
            onClick={() => setMaxSeqIdx(Math.max(1, effectiveIdx - 1))}
            className="rounded border border-ps-border bg-ps-panel p-1 text-slate-200 hover:border-slate-500"
            title="Step Back"
          >
            <SkipBack className="h-3.5 w-3.5" />
          </button>
          <button
            onClick={() =>
              setMaxSeqIdx(Math.min(filtered.length, effectiveIdx + 1))
            }
            className="rounded border border-ps-border bg-ps-panel p-1 text-slate-200 hover:border-slate-500"
            title="Step Forward"
          >
            <SkipForward className="h-3.5 w-3.5" />
          </button>
          <button
            onClick={() => setMaxSeqIdx(null)}
            className="rounded border border-ps-border bg-ps-panel px-2 py-1 text-slate-300 hover:border-slate-500"
            title="Jump to Latest"
          >
            <RotateCcw className="mr-1 inline h-3 w-3" />
            All ({effectiveIdx}/{filtered.length})
          </button>
          <input
            type="range"
            min={1}
            max={Math.max(1, filtered.length)}
            value={effectiveIdx}
            onChange={(e) => setMaxSeqIdx(Number(e.target.value))}
            className="w-36 accent-ps-accent"
          />
        </div>

        <div className="flex items-center gap-4">
          <label className="flex cursor-pointer items-center gap-1.5 text-slate-300">
            <Filter className="h-3.5 w-3.5 text-slate-400" />
            <input
              type="checkbox"
              checked={hideHeartbeats}
              onChange={(e) => setHideHeartbeats(e.target.checked)}
              className="accent-ps-accent"
            />
            <span>Filter empty heartbeats</span>
          </label>
          <div className="hidden items-center gap-3 text-[11px] text-slate-400 md:flex">
            <span className="flex items-center gap-1">
              <span className="inline-block h-2 w-2 rounded-full bg-cyan-400" /> RPC
            </span>
            <span className="flex items-center gap-1">
              <span className="inline-block h-2 w-2 rounded-full bg-rose-500" /> Drop/Crash
            </span>
            <span className="flex items-center gap-1">
              <span className="inline-block h-2 w-2 rounded-full bg-emerald-400" /> Commit
            </span>
          </div>
        </div>
      </div>

      {/* Main Split: SVG Space-Time Diagram + Event Inspector */}
      <div className="grid min-h-0 flex-1 grid-cols-1 lg:grid-cols-12">
        <div className="overflow-auto lg:col-span-8">
          <svg width={svgWidth} height={svgHeight} className="select-none font-mono text-[11px]">
            <defs>
              <marker
                id="arrow-cyan"
                viewBox="0 0 10 10"
                refX="8"
                refY="5"
                markerWidth="6"
                markerHeight="6"
                orient="auto-start-reverse"
              >
                <path d="M 0 1 L 10 5 L 0 9 z" fill="#22d3ee" />
              </marker>
              <marker
                id="arrow-indigo"
                viewBox="0 0 10 10"
                refX="8"
                refY="5"
                markerWidth="6"
                markerHeight="6"
                orient="auto-start-reverse"
              >
                <path d="M 0 1 L 10 5 L 0 9 z" fill="#818cf8" />
              </marker>
              <marker
                id="arrow-rose"
                viewBox="0 0 10 10"
                refX="8"
                refY="5"
                markerWidth="6"
                markerHeight="6"
                orient="auto-start-reverse"
              >
                <path d="M 0 1 L 10 5 L 0 9 z" fill="#f43f5e" />
              </marker>
            </defs>

            {/* Lifeline Headers & Vertical Lines */}
            {nodes.map((n) => {
              const x = nodeX(n);
              return (
                <g key={n}>
                  <rect
                    x={x - 42}
                    y={8}
                    width={84}
                    height={24}
                    rx={5}
                    fill="#1a2030"
                    stroke="#334155"
                  />
                  <text
                    x={x}
                    y={24}
                    textAnchor="middle"
                    fill="#f8fafc"
                    fontWeight="600"
                  >
                    {n}
                  </text>
                  <line
                    x1={x}
                    y1={34}
                    x2={x}
                    y2={svgHeight - 12}
                    stroke="#1e293b"
                    strokeWidth={2}
                    strokeDasharray="4 4"
                  />
                </g>
              );
            })}

            {/* Event Rows */}
            {visibleEvents.map((ev, i) => {
              const y = topPad + i * rowHeight + 12;
              const isSelected = selectedEvent?.seq === ev.seq;
              const x1 = nodeX(ev.src);
              const x2 = nodeX(ev.dst);

              return (
                <g
                  key={ev.seq}
                  onClick={() => setSelectedSeq(ev.seq)}
                  className="cursor-pointer"
                >
                  {isSelected && (
                    <rect
                      x={4}
                      y={y - 12}
                      width={svgWidth - 8}
                      height={24}
                      rx={4}
                      fill="#f05a28"
                      fillOpacity={0.12}
                    />
                  )}
                  <text x={10} y={y + 3} fill="#64748b" fontSize={10}>
                    {ev.ts_ms}ms
                  </text>

                  {/* Partition / Heal global banner */}
                  {(ev.type === 'partition' || ev.type === 'heal') && (
                    <g>
                      <rect
                        x={leftPad - 10}
                        y={y - 9}
                        width={nodes.length * colWidth + 20}
                        height={18}
                        rx={3}
                        fill={ev.type === 'partition' ? '#4c0519' : '#064e3b'}
                        stroke={ev.type === 'partition' ? '#f43f5e' : '#10b981'}
                      />
                      <text
                        x={leftPad + (nodes.length * colWidth) / 2}
                        y={y + 4}
                        textAnchor="middle"
                        fill="#f8fafc"
                        fontSize={10}
                      >
                        {ev.summary}
                      </text>
                    </g>
                  )}

                  {/* Single-node events (state / commit / crash / recover) */}
                  {ev.src && !ev.dst && ev.type !== 'partition' && ev.type !== 'heal' && (
                    <g>
                      <circle
                        cx={x1}
                        cy={y}
                        r={5}
                        fill={
                          ev.type === 'commit'
                            ? '#10b981'
                            : ev.type === 'node_crash'
                            ? '#f43f5e'
                            : ev.type === 'node_recover'
                            ? '#38bdf8'
                            : '#f59e0b'
                        }
                      />
                      <text x={x1 + 9} y={y + 3} fill="#e2e8f0" fontSize={10}>
                        {(ev.summary || ev.type).slice(0, 32)}
                      </text>
                    </g>
                  )}

                  {/* Point-to-Point Message Arrows */}
                  {ev.src && ev.dst && (
                    <g>
                      {ev.type === 'rpc_drop' || ev.status === 'dropped' ? (
                        <>
                          <line
                            x1={x1}
                            y1={y - 3}
                            x2={x1 + (x2 - x1) * 0.62}
                            y2={y + 3}
                            stroke="#f43f5e"
                            strokeWidth={1.6}
                            strokeDasharray="4 3"
                            markerEnd="url(#arrow-rose)"
                          />
                          <text
                            x={x1 + (x2 - x1) * 0.66}
                            y={y + 4}
                            fill="#fb7185"
                            fontWeight="bold"
                          >
                            ✕ DROP
                          </text>
                        </>
                      ) : (
                        <>
                          <line
                            x1={x1}
                            y1={y - 3}
                            x2={x2}
                            y2={y + 3}
                            stroke={ev.type === 'rpc_reply' ? '#818cf8' : '#22d3ee'}
                            strokeWidth={1.6}
                            markerEnd={
                              ev.type === 'rpc_reply'
                                ? 'url(#arrow-indigo)'
                                : 'url(#arrow-cyan)'
                            }
                          />
                          <text
                            x={(x1 + x2) / 2}
                            y={y - 4}
                            textAnchor="middle"
                            fill={ev.type === 'rpc_reply' ? '#c7d2fe' : '#a5f3fc'}
                            fontSize={10}
                          >
                            {(ev.summary || ev.rpc || ev.type).slice(0, 28)}
                          </text>
                        </>
                      )}
                    </g>
                  )}
                </g>
              );
            })}
          </svg>
        </div>

        {/* Event Inspector Side Panel */}
        <div className="border-t border-ps-border bg-ps-surface p-3 text-xs lg:col-span-4 lg:border-l lg:border-t-0">
          <div className="mb-2 font-semibold uppercase tracking-wider text-slate-400">
            Selected Trace Event
          </div>
          {selectedEvent ? (
            <div className="space-y-2">
              <div className="flex items-center justify-between rounded bg-ps-panel px-2.5 py-1.5">
                <span className="font-mono text-amber-300">
                  #{selectedEvent.seq} • {selectedEvent.type}
                </span>
                <span className="font-mono text-slate-400">
                  t={selectedEvent.ts_ms}ms
                </span>
              </div>
              {selectedEvent.summary && (
                <div className="rounded border border-ps-border bg-[#0d1017] p-2 text-slate-200">
                  {selectedEvent.summary}
                </div>
              )}
              <pre className="max-h-56 overflow-auto rounded border border-ps-border bg-[#090c12] p-2.5 font-mono text-[11px] text-cyan-200">
                {JSON.stringify(selectedEvent, null, 2)}
              </pre>
            </div>
          ) : (
            <p className="text-slate-500">Click any arrow or node marker to inspect.</p>
          )}
        </div>
      </div>
    </div>
  );
}
