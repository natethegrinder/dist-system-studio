'use client';

import React, { useEffect, useMemo, useState } from 'react';
import Link from 'next/link';
import {
  Activity,
  Award,
  BookOpen,
  CheckCircle2,
  Clock,
  Cpu,
  FlaskConical,
  Layers,
  Play,
  Server,
} from 'lucide-react';
import { fetchCurriculumBundle, fetchDaemonHealth } from '@/lib/api';
import type {
  CourseManifest,
  DaemonHealth,
  LessonProgress,
  TestRunRecord,
} from '@/types/studio';

export default function CourseOverviewPage() {
  const [manifest, setManifest] = useState<CourseManifest | null>(null);
  const [progress, setProgress] = useState<LessonProgress[]>([]);
  const [lastVisited, setLastVisited] = useState<LessonProgress | null>(null);
  const [recentRuns, setRecentRuns] = useState<TestRunRecord[]>([]);
  const [health, setHealth] = useState<DaemonHealth | null>(null);
  const [error, setError] = useState<string | null>(null);

  useEffect(() => {
    fetchDaemonHealth()
      .then(setHealth)
      .catch(() => setHealth(null));

    fetchCurriculumBundle()
      .then((res) => {
        setManifest(res.manifest);
        setProgress(res.progress || []);
        setLastVisited(res.lastVisited);
        setRecentRuns(res.recentTestRuns || []);
      })
      .catch((e: Error) => setError(e.message));
  }, []);

  const progressMap = useMemo(() => {
    const map: Record<string, LessonProgress> = {};
    for (const p of progress) map[p.lessonId] = p;
    return map;
  }, [progress]);

  const stats = useMemo(() => {
    if (!manifest) return { total: 0, done: 0, labs: 0, pct: 0 };
    const lessons = manifest.phases.flatMap((p) =>
      p.modules.flatMap((m) => m.lessons)
    );
    const done = lessons.filter((l) => progressMap[l.id]?.completed).length;
    const labs = lessons.filter((l) => Boolean(l.labId)).length;
    const pct = lessons.length > 0 ? Math.round((done / lessons.length) * 100) : 0;
    return { total: lessons.length, done, labs, pct };
  }, [manifest, progressMap]);

  const resumeHref = lastVisited
    ? `/learn/${lastVisited.phaseId}/${lastVisited.lessonId}`
    : '/learn/phase-01-foundations/01-mapreduce-dataflow';

  return (
    <div className="min-h-screen bg-ps-bg">
      {/* Top Pluralsight Brand Bar */}
      <nav className="flex h-14 items-center justify-between border-b border-ps-border bg-[#111520] px-6">
        <div className="flex items-center gap-3">
          <div className="flex h-8 w-8 items-center justify-center rounded-lg bg-gradient-to-br from-ps-accent to-ps-pink text-xs font-extrabold text-white">
            DS
          </div>
          <div>
            <div className="text-sm font-bold tracking-tight text-white">
              DistSys Studio
            </div>
            <div className="text-[11px] text-slate-400">
              Local Interactive Learning Platform • MIT 6.5840
            </div>
          </div>
        </div>

        <div
          className={`flex items-center gap-2 rounded-full border px-3 py-1 font-mono text-xs ${
            health
              ? 'border-emerald-500/40 bg-emerald-950/40 text-emerald-300'
              : 'border-rose-500/40 bg-rose-950/40 text-rose-300'
          }`}
        >
          <Server className="h-3.5 w-3.5" />
          <span
            className={`h-2 w-2 rounded-full ${
              health ? 'bg-emerald-400' : 'bg-rose-500'
            }`}
          />
          <span>
            Daemon: {health ? `Connected (${health.goVersion})` : 'Offline (:8080)'}
          </span>
        </div>
      </nav>

      <main className="mx-auto max-w-6xl space-y-8 px-6 py-8">
        {error && (
          <div className="rounded-xl border border-rose-500/50 bg-rose-950/30 p-4 text-sm text-rose-200">
            Could not reach local Go daemon on{' '}
            <code className="font-mono">http://localhost:8080</code> ({error}).
            Run <code className="rounded bg-black/40 px-1.5 py-0.5 font-mono">make dev</code>{' '}
            from the repository root to start both servers concurrently.
          </div>
        )}

        {/* Pluralsight Course Hero Header */}
        <section className="relative overflow-hidden rounded-2xl border border-ps-border bg-gradient-to-br from-[#171d2e] via-[#131824] to-[#0e121b] p-7 shadow-xl">
          <div className="flex flex-col justify-between gap-6 lg:flex-row lg:items-center">
            <div className="max-w-3xl space-y-3">
              <div className="inline-flex items-center gap-2 rounded-full border border-ps-accent/40 bg-ps-accent/15 px-3 py-1 text-xs font-semibold text-amber-200">
                <span>SKILL PATH • SYSTEMS & AI INFRASTRUCTURE</span>
              </div>
              <h1 className="text-2xl font-extrabold tracking-tight text-white md:text-3xl">
                {manifest?.courseTitle ||
                  'MIT 6.5840: Distributed Systems & Modern Infrastructure'}
              </h1>
              <p className="text-sm leading-relaxed text-slate-300">
                {manifest?.subtitle ||
                  'Master RPCs, Raft Consensus, Sharding, Distributed Caching, and Production Bridges to Kubernetes/etcd, vLLM/SGLang, Spark, and S3.'}
              </p>

              <div className="flex flex-wrap items-center gap-4 pt-1 text-xs text-slate-300">
                <span className="flex items-center gap-1.5">
                  <Layers className="h-4 w-4 text-ps-accent" /> 5 Structured Phases
                </span>
                <span className="flex items-center gap-1.5">
                  <BookOpen className="h-4 w-4 text-cyan-400" /> {stats.total || 22}{' '}
                  Interactive Lessons
                </span>
                <span className="flex items-center gap-1.5">
                  <FlaskConical className="h-4 w-4 text-emerald-400" />{' '}
                  {stats.labs || 8} Native Go Mini-Labs (-race)
                </span>
                <span className="flex items-center gap-1.5">
                  <Clock className="h-4 w-4 text-amber-400" /> ~13.5 Hours
                </span>
              </div>
            </div>

            {/* Progress Card + Resume CTA */}
            <div className="w-full shrink-0 rounded-xl border border-ps-border bg-[#0d1017]/90 p-5 lg:w-72">
              <div className="flex items-center justify-between text-xs text-slate-300">
                <span className="font-semibold">Course Mastery</span>
                <span className="font-mono font-bold text-white">
                  {stats.pct}%
                </span>
              </div>
              <div className="mt-2 h-2 w-full overflow-hidden rounded-full bg-slate-800">
                <div
                  className="h-full bg-gradient-to-r from-ps-accent to-ps-pink transition-all"
                  style={{ width: `${stats.pct}%` }}
                />
              </div>
              <div className="mt-2 text-[11px] text-slate-400">
                {stats.done} of {stats.total} modules completed •{' '}
                {recentRuns.filter((r) => r.passed).length} passing lab runs
              </div>

              <Link
                href={resumeHref}
                className="mt-4 flex w-full items-center justify-center gap-2 rounded-lg bg-gradient-to-r from-ps-accent to-ps-pink px-4 py-2.5 text-xs font-bold text-white shadow hover:opacity-95"
              >
                <Play className="h-4 w-4 fill-current" />
                {lastVisited ? 'Resume Learning' : 'Start Course'}
              </Link>
            </div>
          </div>
        </section>

        {/* Featured Quick-Launch Studios */}
        <section className="grid grid-cols-1 gap-4 md:grid-cols-3">
          <Link
            href="/learn/phase-02-consensus/01-raft-leader-election"
            className="group rounded-xl border border-ps-border bg-ps-surface p-4 transition hover:border-ps-accent"
          >
            <div className="flex items-center gap-2 text-xs font-bold text-amber-300">
              <Activity className="h-4 w-4" /> Interactive Simulator + Lab 2.1
            </div>
            <div className="mt-1.5 text-sm font-bold text-white group-hover:text-ps-accent">
              Raft Consensus & Lamport Space-Time Studio
            </div>
            <p className="mt-1 text-xs text-slate-400">
              Crash leaders, partition quorums, step RPCs backward/forward, and run{' '}
              <code>go test -race</code> on your election state machine.
            </p>
          </Link>

          <Link
            href="/learn/phase-03-sharding-tx/02-live-shard-migration"
            className="group rounded-xl border border-ps-border bg-ps-surface p-4 transition hover:border-ps-accent"
          >
            <div className="flex items-center gap-2 text-xs font-bold text-cyan-300">
              <Layers className="h-4 w-4" /> Consistent Hash Ring + RDMA Lens
            </div>
            <div className="mt-1.5 text-sm font-bold text-white group-hover:text-ps-accent">
              Zero-Downtime Shard Migration & P/D Disaggregation
            </div>
            <p className="mt-1 text-xs text-slate-400">
              Compare MIT Lab 5B PullShard handoffs directly against vLLM/SGLang
              GPUDirect RDMA KV-cache transfers.
            </p>
          </Link>

          <Link
            href="/learn/phase-04-caching-consistency/03-llm-prefix-caching-routing"
            className="group rounded-xl border border-ps-border bg-ps-surface p-4 transition hover:border-ps-accent"
          >
            <div className="flex items-center gap-2 text-xs font-bold text-fuchsia-300">
              <Cpu className="h-4 w-4" /> AI Serving Bridge + Lab 4.2
            </div>
            <div className="mt-1.5 text-sm font-bold text-white group-hover:text-ps-accent">
              RadixAttention & PagedAttention Prefix Router
            </div>
            <p className="mt-1 text-xs text-slate-400">
              Implement cache-affinity + load-balancing request routing for
              multi-GPU LLM clusters.
            </p>
          </Link>
        </section>

        {/* Full 5-Phase Curriculum Tree */}
        {manifest && (
          <section className="space-y-4">
            <h2 className="text-lg font-bold text-white">
              Course Curriculum (5 Phases)
            </h2>
            <div className="space-y-4">
              {manifest.phases.map((phase) => {
                const phaseLessons = phase.modules.flatMap((m) => m.lessons);
                const phaseDone = phaseLessons.filter(
                  (l) => progressMap[l.id]?.completed
                ).length;

                return (
                  <div
                    key={phase.id}
                    className="overflow-hidden rounded-xl border border-ps-border bg-ps-surface"
                  >
                    <div className="flex flex-wrap items-center justify-between gap-2 border-b border-ps-border bg-ps-panel/60 px-5 py-3.5">
                      <div>
                        <div className="text-sm font-bold text-white">
                          Phase {phase.number}: {phase.title}
                        </div>
                        <p className="mt-0.5 text-xs text-slate-400">
                          {phase.description}
                        </p>
                      </div>
                      <div className="font-mono text-xs text-emerald-300">
                        {phaseDone}/{phaseLessons.length} Completed •{' '}
                        {phase.estimatedMinutes}m
                      </div>
                    </div>

                    <div className="divide-y divide-ps-border/50 px-5 py-2">
                      {phaseLessons.map((les) => {
                        const done = Boolean(progressMap[les.id]?.completed);
                        return (
                          <Link
                            key={les.id}
                            href={`/learn/${phase.id}/${les.id}`}
                            className="flex items-center justify-between gap-4 py-2.5 text-xs transition hover:text-ps-accent"
                          >
                            <div className="flex items-center gap-2.5">
                              {done ? (
                                <CheckCircle2 className="h-4 w-4 shrink-0 text-emerald-400" />
                              ) : les.isSummary ? (
                                <Award className="h-4 w-4 shrink-0 text-amber-400" />
                              ) : (
                                <Play className="h-3.5 w-3.5 shrink-0 text-slate-500" />
                              )}
                              <span
                                className={`font-medium ${
                                  les.isSummary ? 'text-amber-200' : 'text-slate-100'
                                }`}
                              >
                                {les.title}
                              </span>
                            </div>

                            <div className="flex shrink-0 items-center gap-2">
                              {les.labId && (
                                <span className="rounded bg-cyan-500/15 px-2 py-0.5 font-mono text-[11px] text-cyan-300">
                                  {les.labId}
                                </span>
                              )}
                              {les.isSummary && (
                                <span className="rounded bg-amber-500/20 px-2 py-0.5 text-[10px] font-bold text-amber-300">
                                  SUMMARY
                                </span>
                              )}
                              <span className="w-10 text-right font-mono text-slate-400">
                                {les.durationMinutes}m
                              </span>
                            </div>
                          </Link>
                        );
                      })}
                    </div>
                  </div>
                );
              })}
            </div>
          </section>
        )}
      </main>
    </div>
  );
}
