'use client';

import React, { useMemo, useState } from 'react';
import Link from 'next/link';
import {
  Award,
  CheckCircle2,
  ChevronDown,
  ChevronRight,
  Circle,
  Clock,
  FlaskConical,
  PlayCircle,
  Search,
} from 'lucide-react';
import type { CourseManifest, LessonProgress } from '@/types/studio';

interface Props {
  manifest: CourseManifest;
  progressMap: Record<string, LessonProgress>;
  activePhaseId: string;
  activeLessonId: string;
}

export function CourseSidebar({
  manifest,
  progressMap,
  activePhaseId,
  activeLessonId,
}: Props) {
  const [query, setQuery] = useState('');
  const [collapsedPhases, setCollapsedPhases] = useState<Record<string, boolean>>(
    {}
  );

  const togglePhase = (id: string) => {
    setCollapsedPhases((prev) => ({ ...prev, [id]: !prev[id] }));
  };

  const qLower = query.trim().toLowerCase();

  const filteredPhases = useMemo(() => {
    if (!qLower) return manifest.phases;
    return manifest.phases
      .map((p) => ({
        ...p,
        modules: p.modules
          .map((m) => ({
            ...m,
            lessons: m.lessons.filter(
              (l) =>
                l.title.toLowerCase().includes(qLower) ||
                (l.labId && l.labId.toLowerCase().includes(qLower)) ||
                p.shortTitle.toLowerCase().includes(qLower)
            ),
          }))
          .filter((m) => m.lessons.length > 0),
      }))
      .filter((p) => p.modules.length > 0);
  }, [manifest.phases, qLower]);

  return (
    <aside className="flex h-full w-80 shrink-0 flex-col border-r border-ps-border bg-[#111520]">
      {/* Course Title + Search */}
      <div className="border-b border-ps-border p-3.5">
        <div className="text-[11px] font-bold uppercase tracking-wider text-ps-accent">
          Table of Contents
        </div>
        <div className="mt-0.5 line-clamp-1 text-sm font-bold text-white">
          {manifest.courseTitle}
        </div>
        <div className="relative mt-2.5">
          <Search className="pointer-events-none absolute left-2.5 top-2 h-3.5 w-3.5 text-slate-500" />
          <input
            type="text"
            value={query}
            onChange={(e) => setQuery(e.target.value)}
            placeholder="Filter lessons or mini-labs..."
            className="w-full rounded-lg border border-ps-border bg-[#0b0e15] py-1.5 pl-8 pr-2.5 text-xs text-slate-200 placeholder:text-slate-500 focus:border-ps-accent focus:outline-none"
          />
        </div>
      </div>

      {/* Collapsible Phase -> Module -> Lesson Tree */}
      <div className="flex-1 overflow-y-auto p-2 space-y-2">
        {filteredPhases.map((phase) => {
          const allLessons = phase.modules.flatMap((m) => m.lessons);
          const doneCount = allLessons.filter(
            (l) => progressMap[l.id]?.completed
          ).length;
          const isCollapsed = Boolean(collapsedPhases[phase.id]) && !qLower;

          return (
            <div
              key={phase.id}
              className="overflow-hidden rounded-xl border border-ps-border/80 bg-ps-surface/70"
            >
              {/* Phase Accordion Header */}
              <button
                onClick={() => togglePhase(phase.id)}
                className="flex w-full items-center justify-between gap-2 bg-ps-panel/60 px-3 py-2.5 text-left hover:bg-ps-panel"
              >
                <div className="min-w-0">
                  <div className="flex items-center gap-1.5 text-xs font-bold text-white">
                    {isCollapsed ? (
                      <ChevronRight className="h-3.5 w-3.5 shrink-0 text-slate-400" />
                    ) : (
                      <ChevronDown className="h-3.5 w-3.5 shrink-0 text-ps-accent" />
                    )}
                    <span className="truncate">{phase.shortTitle}</span>
                  </div>
                  <div className="mt-0.5 flex items-center gap-2 pl-5 text-[10px] text-slate-400">
                    <span className="flex items-center gap-0.5">
                      <Clock className="h-2.5 w-2.5" /> {phase.estimatedMinutes}m
                    </span>
                    <span>•</span>
                    <span className="font-mono text-emerald-300">
                      {doneCount}/{allLessons.length} done
                    </span>
                  </div>
                </div>
              </button>

              {/* Modules & Lessons */}
              {!isCollapsed && (
                <div className="divide-y divide-ps-border/40 px-1.5 py-1.5">
                  {phase.modules.map((mod) => (
                    <div key={mod.id} className="py-1.5 first:pt-0 last:pb-0">
                      <div className="px-2 pb-1 text-[10px] font-semibold uppercase tracking-wider text-slate-400">
                        {mod.title}
                      </div>
                      <div className="space-y-0.5">
                        {mod.lessons.map((les) => {
                          const isCurrent =
                            phase.id === activePhaseId &&
                            les.id === activeLessonId;
                          const isDone = Boolean(progressMap[les.id]?.completed);

                          return (
                            <Link
                              key={les.id}
                              href={`/learn/${phase.id}/${les.id}`}
                              className={`group flex items-start gap-2 rounded-lg px-2 py-2 text-xs transition ${
                                isCurrent
                                  ? 'bg-gradient-to-r from-ps-accent/25 to-ps-pink/15 text-white ring-1 ring-ps-accent/60'
                                  : les.isSummary
                                  ? 'bg-amber-950/15 text-amber-100 hover:bg-ps-panel'
                                  : 'text-slate-300 hover:bg-ps-panel hover:text-white'
                              }`}
                            >
                              <div className="mt-0.5 shrink-0">
                                {isDone ? (
                                  <CheckCircle2 className="h-4 w-4 text-emerald-400" />
                                ) : isCurrent ? (
                                  <PlayCircle className="h-4 w-4 text-ps-accent" />
                                ) : les.isSummary ? (
                                  <Award className="h-4 w-4 text-amber-400" />
                                ) : (
                                  <Circle className="h-3.5 w-3.5 text-slate-600 group-hover:text-slate-400" />
                                )}
                              </div>

                              <div className="min-w-0 flex-1">
                                <div className="line-clamp-2 leading-snug font-medium">
                                  {les.title}
                                </div>
                                <div className="mt-1 flex flex-wrap items-center gap-1.5 text-[10px] text-slate-400">
                                  <span>{les.durationMinutes}m</span>
                                  {les.labId && (
                                    <span className="inline-flex items-center gap-0.5 rounded bg-cyan-500/15 px-1.5 py-0.2 font-mono text-cyan-300">
                                      <FlaskConical className="h-2.5 w-2.5" />
                                      {les.labId}
                                    </span>
                                  )}
                                  {les.isSummary && (
                                    <span className="rounded bg-amber-500/20 px-1.5 py-0.2 font-semibold text-amber-300">
                                      PHASE SUMMARY
                                    </span>
                                  )}
                                </div>
                              </div>
                            </Link>
                          );
                        })}
                      </div>
                    </div>
                  ))}
                </div>
              )}
            </div>
          );
        })}
      </div>
    </aside>
  );
}
