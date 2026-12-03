'use client';

import React from 'react';
import Link from 'next/link';
import {
  BookOpen,
  CheckCircle2,
  ChevronLeft,
  ChevronRight,
  Home,
  Bot,
  NotebookPen,
  PanelLeftClose,
  PanelLeftOpen,
  Server,
} from 'lucide-react';
import type { DaemonHealth, LessonDetail } from '@/types/studio';

interface Props {
  sidebarOpen: boolean;
  onToggleSidebar: () => void;
  lesson: LessonDetail | null;
  completedCount: number;
  totalLessons: number;
  isLessonCompleted: boolean;
  onToggleComplete: () => void;
  notesOpen: boolean;
  onToggleNotes: () => void;
  agyOpen: boolean;
  onToggleAgy: () => void;
  daemonHealth: DaemonHealth | null;
}

export function PlayerHeader({
  sidebarOpen,
  onToggleSidebar,
  lesson,
  completedCount,
  totalLessons,
  isLessonCompleted,
  onToggleComplete,
  notesOpen,
  onToggleNotes,
  agyOpen,
  onToggleAgy,
  daemonHealth,
}: Props) {
  const pct =
    totalLessons > 0 ? Math.round((completedCount / totalLessons) * 100) : 0;

  return (
    <header className="flex h-14 shrink-0 items-center justify-between border-b border-ps-border bg-[#111520] px-3 text-xs">
      {/* Left: Sidebar Toggle + Logo + Breadcrumb */}
      <div className="flex min-w-0 items-center gap-2.5">
        <button
          onClick={onToggleSidebar}
          className="rounded-lg border border-ps-border bg-ps-panel p-1.5 text-slate-300 hover:border-slate-500 hover:text-white"
          title={sidebarOpen ? 'Hide Table of Contents' : 'Show Table of Contents'}
        >
          {sidebarOpen ? (
            <PanelLeftClose className="h-4 w-4" />
          ) : (
            <PanelLeftOpen className="h-4 w-4" />
          )}
        </button>

        <Link
          href="/"
          className="flex items-center gap-2 rounded-lg px-2 py-1 font-bold tracking-tight text-white hover:bg-ps-panel"
        >
          <span className="flex h-6 w-6 items-center justify-center rounded bg-gradient-to-br from-ps-accent to-ps-pink text-[11px] font-extrabold text-white">
            DS
          </span>
          <span className="hidden sm:inline">DistSys Studio</span>
        </Link>

        {lesson && (
          <div className="hidden min-w-0 items-center gap-1.5 text-slate-400 lg:flex">
            <span>/</span>
            <Link href="/" className="hover:text-slate-200">
              <Home className="inline h-3.5 w-3.5" />
            </Link>
            <span>/</span>
            <span className="truncate max-w-[180px] text-slate-300">
              {lesson.phaseTitle.split(':')[0]}
            </span>
            <span>/</span>
            <span className="truncate max-w-[260px] font-medium text-white">
              {lesson.summary.title}
            </span>
          </div>
        )}
      </div>

      {/* Right: Progress + Prev/Next + Complete + Notes + Daemon Health */}
      <div className="flex items-center gap-2">
        {/* Global Progress Bar */}
        <div className="hidden items-center gap-2 rounded-lg border border-ps-border bg-ps-surface px-2.5 py-1 md:flex">
          <BookOpen className="h-3.5 w-3.5 text-ps-accent" />
          <div className="w-20 overflow-hidden rounded-full bg-slate-800 h-1.5">
            <div
              className="h-full bg-gradient-to-r from-ps-accent to-ps-pink transition-all"
              style={{ width: `${pct}%` }}
            />
          </div>
          <span className="font-mono text-[11px] text-slate-300">
            {completedCount}/{totalLessons} ({pct}%)
          </span>
        </div>

        {/* Prev / Next Clip Navigation */}
        {lesson && (
          <div className="flex items-center gap-1">
            {lesson.prevLessonRoute ? (
              <Link
                href={lesson.prevLessonRoute}
                className="flex items-center gap-0.5 rounded-lg border border-ps-border bg-ps-panel px-2 py-1.5 text-slate-200 hover:border-slate-500"
                title="Previous Lesson"
              >
                <ChevronLeft className="h-3.5 w-3.5" />
                <span className="hidden xl:inline">Prev</span>
              </Link>
            ) : (
              <span className="rounded-lg border border-ps-border/40 px-2 py-1.5 text-slate-600">
                <ChevronLeft className="h-3.5 w-3.5" />
              </span>
            )}
            {lesson.nextLessonRoute ? (
              <Link
                href={lesson.nextLessonRoute}
                className="flex items-center gap-0.5 rounded-lg border border-ps-border bg-ps-panel px-2 py-1.5 text-slate-200 hover:border-slate-500"
                title="Next Lesson"
              >
                <span className="hidden xl:inline">Next</span>
                <ChevronRight className="h-3.5 w-3.5" />
              </Link>
            ) : (
              <span className="rounded-lg border border-ps-border/40 px-2 py-1.5 text-slate-600">
                <ChevronRight className="h-3.5 w-3.5" />
              </span>
            )}
          </div>
        )}

        {/* Mark Complete Button */}
        {lesson && (
          <button
            onClick={onToggleComplete}
            className={`flex items-center gap-1.5 rounded-lg border px-2.5 py-1.5 font-semibold transition ${
              isLessonCompleted
                ? 'border-emerald-500/50 bg-emerald-950/50 text-emerald-300'
                : 'border-ps-border bg-ps-panel text-slate-200 hover:border-emerald-500/40'
            }`}
          >
            <CheckCircle2 className="h-3.5 w-3.5" />
            <span className="hidden sm:inline">
              {isLessonCompleted ? 'Completed' : 'Mark Complete'}
            </span>
          </button>
        )}

        {/* Study Notes Drawer Button */}
        {lesson && (
          <button
            onClick={onToggleNotes}
            className={`flex items-center gap-1 rounded-lg border px-2.5 py-1.5 font-medium ${
              notesOpen
                ? 'border-ps-accent bg-ps-accent/20 text-white'
                : 'border-ps-border bg-ps-panel text-slate-300 hover:text-white'
            }`}
            title="Troubleshooting & Study Notes"
          >
            <NotebookPen className="h-3.5 w-3.5" />
            <span className="hidden md:inline">Notes</span>
          </button>
        )}

        {/* AI Mode (local agents) */}
        {lesson && (
          <button
            onClick={onToggleAgy}
            className={`flex items-center gap-1 rounded-lg border px-2.5 py-1.5 font-medium ${
              agyOpen
                ? 'border-ps-accent bg-ps-accent/20 text-white'
                : 'border-ps-border bg-ps-panel text-slate-300 hover:text-white'
            }`}
            title="AI Mode: prompt local agy or Codex (per session)"
          >
            <Bot className="h-3.5 w-3.5" />
            <span className="hidden md:inline">AI</span>
          </button>
        )}

        {/* Daemon Health Badge */}
        <div
          className={`flex items-center gap-1.5 rounded-full border px-2.5 py-1 font-mono text-[11px] ${
            daemonHealth
              ? 'border-emerald-500/40 bg-emerald-950/40 text-emerald-300'
              : 'border-rose-500/40 bg-rose-950/40 text-rose-300'
          }`}
          title={
            daemonHealth
              ? `${daemonHealth.goVersion} • SQLite: ${daemonHealth.dbPath}`
              : 'Start daemon on localhost:8080 (`make dev`)'
          }
        >
          <Server className="h-3 w-3" />
          <span
            className={`h-2 w-2 rounded-full ${
              daemonHealth ? 'bg-emerald-400' : 'bg-rose-500'
            }`}
          />
          <span>{daemonHealth ? 'Connected' : 'Offline'}</span>
        </div>
      </div>
    </header>
  );
}
