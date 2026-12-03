'use client';

import React, { useEffect, useRef, useState } from 'react';
import dynamic from 'next/dynamic';
import {
  Activity,
  BookmarkPlus,
  CheckCircle2,
  Circle,
  CopyCheck,
  FileCode2,
  Flame,
  GitCompare,
  Loader2,
  Play,
  RotateCcw,
  Save,
  Terminal,
  WifiOff,
  XCircle,
} from 'lucide-react';
import {
  createWorkspaceSnapshot,
  fetchSolutionFiles,
  fetchWorkspaceBundle,
  resetWorkspace,
  saveWorkspaceFiles,
  startLabRunWebSocket,
} from '@/lib/api';
import { ensureLocalMonaco } from '@/lib/monaco-setup';
import type {
  TestRunRecord,
  TestStatusEvent,
  TraceEvent,
  WorkspaceSnapshot,
  WorkspaceState,
} from '@/types/studio';
import { SpaceTimeTraceViewer } from '@/components/simulators/SpaceTimeTraceViewer';

const MonacoEditor = dynamic(
  () => import('@monaco-editor/react').then((m) => m.Editor),
  { ssr: false }
);

const MonacoDiffEditor = dynamic(
  () => import('@monaco-editor/react').then((m) => m.DiffEditor),
  { ssr: false }
);

const ALL_LAB_IDS = [
  { id: 'mini-lab-1.1', label: '1.1: MapReduce Coordinator & Stragglers' },
  { id: 'mini-lab-1.2', label: '1.2: Linearizable KV & RPC Dedup' },
  { id: 'mini-lab-2.1', label: '2.1: Raft Leader Election' },
  { id: 'mini-lab-2.2', label: '2.2: Raft Log Replication & Figure-8' },
  { id: 'mini-lab-3.1', label: '3.1: Shard Config Controller' },
  { id: 'mini-lab-3.2', label: '3.2: Atomic Live Shard Migration' },
  { id: 'mini-lab-4.1', label: '4.1: Memcached Lease Coherence' },
  { id: 'mini-lab-4.2', label: '4.2: Prefix-Aware LLM Router' },
];

interface Props {
  defaultLabId?: string;
  onAllTasksPassed?: () => void;
}

export function PlaygroundTab({ defaultLabId, onAllTasksPassed }: Props) {
  const [selectedLabId, setSelectedLabId] = useState<string>(
    defaultLabId || 'mini-lab-1.1'
  );
  const [monacoReady, setMonacoReady] = useState<boolean>(false);
  const [workspace, setWorkspace] = useState<WorkspaceState | null>(null);
  const [files, setFiles] = useState<Record<string, string>>({});
  const [activeFile, setActiveFile] = useState<string>('');
  const [isReadOnlyTab, setIsReadOnlyTab] = useState<boolean>(false);

  const [diffMode, setDiffMode] = useState<boolean>(false);
  const [solutionFiles, setSolutionFiles] = useState<Record<string, string>>({});

  const [snapshots, setSnapshots] = useState<WorkspaceSnapshot[]>([]);
  const [recentRuns, setRecentRuns] = useState<TestRunRecord[]>([]);

  // Fault Injection Controls
  const [packetLoss20, setPacketLoss20] = useState<boolean>(false);
  const [simDelayMs, setSimDelayMs] = useState<number>(0);
  const [simPartition, setSimPartition] = useState<string>('');

  // Live Execution State
  const [running, setRunning] = useState<boolean>(false);
  const [bottomView, setBottomView] = useState<'terminal' | 'trace'>('terminal');
  const [logs, setLogs] = useState<string[]>([]);
  const [traces, setTraces] = useState<TraceEvent[]>([]);
  const [taskStatuses, setTaskStatuses] = useState<
    Record<string, TestStatusEvent['status']>
  >({});
  const [lastSummary, setLastSummary] = useState<{
    passed: boolean;
    raceDetected: boolean;
    durationMs: number;
    traceCount: number;
  } | null>(null);

  const wsRef = useRef<WebSocket | null>(null);
  const logEndRef = useRef<HTMLDivElement | null>(null);

  useEffect(() => {
    ensureLocalMonaco().then(() => setMonacoReady(true));
    return () => {
      wsRef.current?.close();
    };
  }, []);

  useEffect(() => {
    if (defaultLabId) {
      setSelectedLabId(defaultLabId);
    }
  }, [defaultLabId]);

  useEffect(() => {
    let active = true;
    setDiffMode(false);
    setLogs([]);
    setTraces([]);
    setTaskStatuses({});
    setLastSummary(null);

    fetchWorkspaceBundle(selectedLabId)
      .then((bundle) => {
        if (!active) return;
        setWorkspace(bundle.workspace);
        setFiles(bundle.workspace.files);
        const first = bundle.workspace.meta.editableFiles[0] || '';
        setActiveFile(first);
        setIsReadOnlyTab(false);
        setSnapshots(bundle.snapshots || []);
        setRecentRuns(bundle.testRuns || []);
      })
      .catch((err: Error) => {
        if (!active) return;
        setLogs([`[Error loading workspace ${selectedLabId}]: ${err.message}`]);
      });

    return () => {
      active = false;
    };
  }, [selectedLabId]);

  useEffect(() => {
    logEndRef.current?.scrollIntoView({ behavior: 'smooth' });
  }, [logs]);

  const handleToggleDiff = async () => {
    if (!diffMode && Object.keys(solutionFiles).length === 0) {
      try {
        const sol = await fetchSolutionFiles(selectedLabId);
        setSolutionFiles(sol.files || {});
      } catch (e) {
        setLogs((prev) => [...prev, `[Failed to load reference solution]: ${String(e)}`]);
      }
    }
    if (isReadOnlyTab && workspace?.meta.editableFiles[0]) {
      setActiveFile(workspace.meta.editableFiles[0]);
      setIsReadOnlyTab(false);
    }
    setDiffMode((d) => !d);
  };

  const handleApplySolution = async () => {
    let sol = solutionFiles;
    if (Object.keys(sol).length === 0) {
      const fetched = await fetchSolutionFiles(selectedLabId);
      sol = fetched.files || {};
      setSolutionFiles(sol);
    }
    if (Object.keys(sol).length > 0) {
      setFiles(sol);
      await saveWorkspaceFiles(selectedLabId, sol);
      setDiffMode(false);
      setLogs((prev) => [
        ...prev,
        '[Studio] Loaded reference solution into workspace. Click "Run with -race" to verify & inspect the visual trace!',
      ]);
    }
  };

  const handleResetStarter = async () => {
    const res = await resetWorkspace(selectedLabId);
    setWorkspace(res.workspace);
    setFiles(res.workspace.files);
    setDiffMode(false);
    setTaskStatuses({});
    setLastSummary(null);
    setLogs(['[Studio] Workspace cleanly reset to immutable starter code.']);
  };

  const handleSaveCheckpoint = async () => {
    const snap = await createWorkspaceSnapshot(selectedLabId, '', files);
    setSnapshots((prev) => [snap, ...prev]);
    setLogs((prev) => [...prev, `[Studio] Saved code checkpoint "${snap.label}".`]);
  };

  const triggerRun = (withRace: boolean) => {
    if (running) {
      wsRef.current?.close();
    }
    setRunning(true);
    setLogs([
      `$ go test -v ${withRace ? '-race ' : ''}./...  [DROP=${
        packetLoss20 ? '20%' : '0%'
      } DELAY=${simDelayMs}ms PARTITION="${simPartition || 'none'}"]`,
    ]);
    setTraces([]);
    setTaskStatuses({});
    setLastSummary(null);

    wsRef.current = startLabRunWebSocket({
      labId: selectedLabId,
      files,
      race: withRace,
      simDropRate: packetLoss20 ? 0.2 : 0.0,
      simDelayMs,
      simPartition,
      onLog: (line) => setLogs((prev) => [...prev, line]),
      onTrace: (ev) => setTraces((prev) => [...prev, ev]),
      onTestStatus: (st) =>
        setTaskStatuses((prev) => ({ ...prev, [st.testName]: st.status })),
      onComplete: (summary) => {
        setRunning(false);
        setLastSummary({
          passed: summary.passed,
          raceDetected: summary.raceDetected,
          durationMs: summary.durationMs,
          traceCount: summary.traceCount,
        });
        if (summary.runRecord) {
          setRecentRuns((prev) => [summary.runRecord!, ...prev.slice(0, 9)]);
        }
        if (summary.passed && onAllTasksPassed) {
          onAllTasksPassed();
        }
      },
      onError: (msg) => {
        setRunning(false);
        setLogs((prev) => [...prev, `[ERROR] ${msg}`]);
      },
    });
  };

  // Clear cached solution when switching labs
  useEffect(() => {
    setSolutionFiles({});
  }, [selectedLabId]);

  const currentCode = isReadOnlyTab
    ? workspace?.readOnlyFiles[activeFile] || ''
    : files[activeFile] || '';

  return (
    <div className="flex h-[calc(100vh-140px)] min-h-[640px] flex-col gap-3">
      {/* Top Fault-Injection & Lab Action Bar */}
      <div className="flex flex-wrap items-center justify-between gap-2 rounded-xl border border-ps-border bg-ps-surface px-3.5 py-2.5 text-xs">
        <div className="flex flex-wrap items-center gap-2">
          {!defaultLabId && (
            <select
              value={selectedLabId}
              onChange={(e) => setSelectedLabId(e.target.value)}
              className="rounded-lg border border-ps-border bg-[#0b0e15] px-2.5 py-1.5 font-mono text-xs text-white"
            >
              {ALL_LAB_IDS.map((item) => (
                <option key={item.id} value={item.id}>
                  {item.label}
                </option>
              ))}
            </select>
          )}

          <button
            onClick={() => triggerRun(false)}
            disabled={running || !workspace}
            className="flex items-center gap-1.5 rounded-lg bg-emerald-600 px-3 py-1.5 font-bold text-white hover:bg-emerald-500 disabled:opacity-50"
          >
            {running ? (
              <Loader2 className="h-3.5 w-3.5 animate-spin" />
            ) : (
              <Play className="h-3.5 w-3.5" />
            )}
            Run Tests
          </button>

          <button
            onClick={() => triggerRun(true)}
            disabled={running || !workspace}
            className="flex items-center gap-1.5 rounded-lg bg-gradient-to-r from-ps-accent to-ps-pink px-3 py-1.5 font-bold text-white hover:opacity-90 disabled:opacity-50"
          >
            <Flame className="h-3.5 w-3.5" />
            Run with -race
          </button>

          <button
            onClick={() => setPacketLoss20((p) => !p)}
            className={`flex items-center gap-1.5 rounded-lg border px-2.5 py-1.5 font-medium transition ${
              packetLoss20
                ? 'border-amber-400 bg-amber-950/60 text-amber-200'
                : 'border-ps-border bg-ps-panel text-slate-300 hover:text-white'
            }`}
          >
            <WifiOff className="h-3.5 w-3.5" />
            Inject 20% Packet Loss
          </button>

          <div className="hidden items-center gap-1.5 rounded-lg border border-ps-border bg-[#0b0e15] px-2 py-1 xl:flex">
            <span className="text-slate-400">Delay:</span>
            <select
              value={simDelayMs}
              onChange={(e) => setSimDelayMs(Number(e.target.value))}
              className="bg-transparent font-mono text-slate-200 focus:outline-none"
            >
              <option value={0}>0ms</option>
              <option value={10}>10ms</option>
              <option value={25}>25ms</option>
            </select>
          </div>
        </div>

        {/* Workspace Controls */}
        <div className="flex flex-wrap items-center gap-2">
          <button
            onClick={() => saveWorkspaceFiles(selectedLabId, files)}
            className="flex items-center gap-1 rounded-lg border border-ps-border bg-ps-panel px-2.5 py-1.5 text-slate-200 hover:border-slate-500"
            title="Save Workspace"
          >
            <Save className="h-3.5 w-3.5" /> Save
          </button>
          <button
            onClick={handleSaveCheckpoint}
            className="flex items-center gap-1 rounded-lg border border-ps-border bg-ps-panel px-2.5 py-1.5 text-slate-200 hover:border-slate-500"
            title="Create SQLite Code Snapshot"
          >
            <BookmarkPlus className="h-3.5 w-3.5" /> Checkpoint
          </button>
          <button
            onClick={handleToggleDiff}
            className={`flex items-center gap-1.5 rounded-lg border px-2.5 py-1.5 font-medium ${
              diffMode
                ? 'border-cyan-400 bg-cyan-950/50 text-cyan-200'
                : 'border-ps-border bg-ps-panel text-slate-200 hover:border-slate-500'
            }`}
          >
            <GitCompare className="h-3.5 w-3.5" />
            {diffMode ? 'Exit Diff' : 'View Solution Diff'}
          </button>
          <button
            onClick={handleResetStarter}
            className="flex items-center gap-1 rounded-lg border border-rose-500/40 bg-rose-950/30 px-2.5 py-1.5 text-rose-200 hover:bg-rose-950/60"
          >
            <RotateCcw className="h-3.5 w-3.5" /> Reset Starter Code
          </button>
        </div>
      </div>

      {/* Main Split: Left Lab Tasks + Right Editor & Dual Terminal/Trace */}
      <div className="grid min-h-0 flex-1 grid-cols-1 gap-3 lg:grid-cols-12">
        {/* Left Lab Guide & Live Task Checklist */}
        <div className="flex flex-col overflow-y-auto rounded-xl border border-ps-border bg-ps-surface p-3.5 text-xs lg:col-span-4 xl:col-span-3">
          {workspace ? (
            <>
              <div className="flex items-center justify-between">
                <span className="rounded bg-ps-accent/20 px-2 py-0.5 font-mono text-[10px] font-bold text-ps-accent">
                  {workspace.meta.id}
                </span>
                <span className="text-[11px] text-slate-400">
                  {workspace.meta.difficulty} • {workspace.meta.estimatedMinutes}m
                </span>
              </div>
              <h3 className="mt-2 text-sm font-bold text-white">
                {workspace.meta.title}
              </h3>
              <p className="mt-1.5 leading-relaxed text-slate-300">
                {workspace.meta.description}
              </p>

              <div className="mt-4 border-t border-ps-border pt-3">
                <div className="mb-2 font-bold uppercase tracking-wider text-slate-400">
                  Unit Test Verification Tasks
                </div>
                <div className="space-y-2">
                  {workspace.meta.tasks.map((task) => {
                    const st = taskStatuses[task.testName];
                    return (
                      <div
                        key={task.id}
                        className="rounded-lg border border-ps-border bg-[#0e121c] p-2.5"
                      >
                        <div className="flex items-start gap-2">
                          {st === 'pass' ? (
                            <CheckCircle2 className="mt-0.5 h-4 w-4 shrink-0 text-emerald-400" />
                          ) : st === 'fail' ? (
                            <XCircle className="mt-0.5 h-4 w-4 shrink-0 text-rose-400" />
                          ) : st === 'running' ? (
                            <Loader2 className="mt-0.5 h-4 w-4 shrink-0 animate-spin text-amber-300" />
                          ) : (
                            <Circle className="mt-0.5 h-3.5 w-3.5 shrink-0 text-slate-600" />
                          )}
                          <div>
                            <div className="font-semibold text-slate-100">
                              {task.title}
                            </div>
                            <div className="mt-0.5 font-mono text-[10px] text-cyan-300">
                              {task.testName}
                            </div>
                            <div className="mt-1 text-[11px] leading-relaxed text-slate-400">
                              Hint: {task.hint}
                            </div>
                          </div>
                        </div>
                      </div>
                    );
                  })}
                </div>
              </div>

              {snapshots.length > 0 && (
                <div className="mt-4 border-t border-ps-border pt-3">
                  <div className="mb-1.5 font-bold uppercase tracking-wider text-slate-400">
                    Saved Checkpoints ({snapshots.length})
                  </div>
                  <div className="space-y-1">
                    {snapshots.slice(0, 4).map((sn) => (
                      <button
                        key={sn.id}
                        onClick={() => {
                          setFiles(sn.files);
                          setDiffMode(false);
                        }}
                        className="flex w-full items-center justify-between rounded border border-ps-border/70 bg-[#0e121c] px-2.5 py-1.5 text-left text-[11px] text-slate-300 hover:border-ps-accent"
                      >
                        <span>{sn.label}</span>
                        <span className="text-[10px] text-slate-500">Restore</span>
                      </button>
                    ))}
                  </div>
                </div>
              )}

              {recentRuns.length > 0 && (
                <div className="mt-4 border-t border-ps-border pt-3">
                  <div className="mb-1 text-[10px] font-bold uppercase tracking-wider text-slate-500">
                    Last Run: {recentRuns[0].passed ? 'PASSED' : 'FAILED'} (
                    {recentRuns[0].durationMs}ms)
                  </div>
                </div>
              )}
            </>
          ) : (
            <div className="text-slate-400">Loading mini-lab workspace...</div>
          )}
        </div>

        {/* Right Column: Monaco Editor (Top 56%) + Terminal / Visual Trace (Bottom 44%) */}
        <div className="flex min-h-0 flex-col gap-3 lg:col-span-8 xl:col-span-9">
          {/* Editor Pane */}
          <div className="flex min-h-0 flex-[1.25] flex-col overflow-hidden rounded-xl border border-ps-border bg-[#0d1017]">
            {/* File Tabs Bar */}
            <div className="flex flex-wrap items-center justify-between border-b border-ps-border bg-ps-surface px-2 py-1 text-xs">
              <div className="flex items-center gap-1">
                {workspace?.meta.editableFiles.map((fname) => (
                  <button
                    key={fname}
                    onClick={() => {
                      setActiveFile(fname);
                      setIsReadOnlyTab(false);
                    }}
                    className={`flex items-center gap-1.5 rounded-md px-2.5 py-1 font-mono text-xs ${
                      activeFile === fname && !isReadOnlyTab
                        ? 'bg-ps-panel font-semibold text-white ring-1 ring-ps-accent/60'
                        : 'text-slate-400 hover:text-slate-200'
                    }`}
                  >
                    <FileCode2 className="h-3.5 w-3.5 text-cyan-400" />
                    {fname}
                  </button>
                ))}
                {workspace?.meta.readOnlyFiles.map((fname) => (
                  <button
                    key={fname}
                    onClick={() => {
                      setDiffMode(false);
                      setActiveFile(fname);
                      setIsReadOnlyTab(true);
                    }}
                    className={`flex items-center gap-1.5 rounded-md px-2.5 py-1 font-mono text-xs ${
                      activeFile === fname && isReadOnlyTab
                        ? 'bg-ps-panel font-semibold text-amber-200 ring-1 ring-amber-400/50'
                        : 'text-slate-400 hover:text-slate-200'
                    }`}
                  >
                    <FileCode2 className="h-3.5 w-3.5 text-amber-400" />
                    {fname} <span className="text-[10px] opacity-65">(test)</span>
                  </button>
                ))}
              </div>

              {diffMode && (
                <button
                  onClick={handleApplySolution}
                  className="flex items-center gap-1 rounded bg-cyan-500/20 px-2.5 py-1 text-[11px] font-semibold text-cyan-200 hover:bg-cyan-500/30"
                >
                  <CopyCheck className="h-3.5 w-3.5" /> Load Reference Solution Into Editor
                </button>
              )}
            </div>

            <div className="min-h-0 flex-1">
              {monacoReady && workspace ? (
                diffMode ? (
                  <MonacoDiffEditor
                    height="100%"
                    language="go"
                    theme="vs-dark"
                    original={files[activeFile] || ''}
                    modified={solutionFiles[activeFile] || ''}
                    options={{
                      readOnly: true,
                      minimap: { enabled: false },
                      fontSize: 12.5,
                      renderSideBySide: true,
                      scrollBeyondLastLine: false,
                    }}
                  />
                ) : (
                  <MonacoEditor
                    height="100%"
                    language="go"
                    theme="vs-dark"
                    value={currentCode}
                    onChange={(val) => {
                      if (!isReadOnlyTab && activeFile) {
                        setFiles((prev) => ({ ...prev, [activeFile]: val || '' }));
                      }
                    }}
                    options={{
                      readOnly: isReadOnlyTab,
                      minimap: { enabled: false },
                      fontSize: 13,
                      tabSize: 4,
                      scrollBeyondLastLine: false,
                      automaticLayout: true,
                    }}
                  />
                )
              ) : (
                <div className="flex h-full items-center justify-center text-xs text-slate-400">
                  Initializing local Go editor...
                </div>
              )}
            </div>
          </div>

          {/* Bottom Pane: Toggle Raw Terminal Logs vs Visual Execution Trace */}
          <div className="flex min-h-0 flex-1 flex-col overflow-hidden rounded-xl border border-ps-border bg-[#090c12]">
            <div className="flex items-center justify-between border-b border-ps-border bg-ps-surface px-3 py-1.5 text-xs">
              <div className="flex items-center gap-1.5">
                <button
                  onClick={() => setBottomView('terminal')}
                  className={`flex items-center gap-1.5 rounded-md px-2.5 py-1 font-semibold ${
                    bottomView === 'terminal'
                      ? 'bg-ps-accent text-white'
                      : 'text-slate-300 hover:bg-ps-panel'
                  }`}
                >
                  <Terminal className="h-3.5 w-3.5" />
                  Live Output Terminal
                </button>
                <button
                  onClick={() => setBottomView('trace')}
                  className={`flex items-center gap-1.5 rounded-md px-2.5 py-1 font-semibold ${
                    bottomView === 'trace'
                      ? 'bg-ps-accent text-white'
                      : 'text-slate-300 hover:bg-ps-panel'
                  }`}
                >
                  <Activity className="h-3.5 w-3.5" />
                  Visual Execution Trace ({traces.length})
                </button>
              </div>

              {lastSummary && (
                <div className="flex items-center gap-2 font-mono text-[11px]">
                  {lastSummary.raceDetected && (
                    <span className="rounded bg-rose-500/20 px-2 py-0.5 font-bold text-rose-300">
                      DATA RACE DETECTED!
                    </span>
                  )}
                  <span
                    className={`rounded px-2 py-0.5 font-bold ${
                      lastSummary.passed
                        ? 'bg-emerald-500/20 text-emerald-300'
                        : 'bg-rose-500/20 text-rose-300'
                    }`}
                  >
                    {lastSummary.passed ? 'PASS' : 'FAIL'} • {lastSummary.durationMs}ms
                  </span>
                </div>
              )}
            </div>

            <div className="min-h-0 flex-1 overflow-auto">
              {bottomView === 'terminal' ? (
                <div className="p-3 font-mono text-xs leading-relaxed text-slate-200">
                  {logs.length === 0 ? (
                    <span className="text-slate-500">
                      Ready. Click &quot;Run Tests&quot; or &quot;Run with -race&quot; to compile and execute inside isolated Go workspace.
                    </span>
                  ) : (
                    logs.map((ln, i) => {
                      const color = ln.includes('--- PASS')
                        ? 'text-emerald-300'
                        : ln.includes('--- FAIL') ||
                          ln.includes('DATA RACE') ||
                          ln.includes('[TIMEOUT]') ||
                          ln.includes('[ERROR]')
                        ? 'text-rose-400 font-semibold'
                        : ln.startsWith('$')
                        ? 'text-cyan-300'
                        : 'text-slate-300';
                      return (
                        <div key={i} className={`whitespace-pre-wrap ${color}`}>
                          {ln}
                        </div>
                      );
                    })
                  )}
                  <div ref={logEndRef} />
                </div>
              ) : (
                <SpaceTimeTraceViewer events={traces} />
              )}
            </div>
          </div>
        </div>
      </div>
    </div>
  );
}
