'use client';

import React, { useCallback, useEffect, useMemo, useState } from 'react';
import { useParams } from 'next/navigation';
import { Activity, BookOpen, Code2, Layers } from 'lucide-react';
import {
  fetchCurriculumBundle,
  fetchDaemonHealth,
  fetchLessonBundle,
  saveLessonProgress,
} from '@/lib/api';
import type {
  CourseManifest,
  DaemonHealth,
  LessonDetail,
  LessonProgress,
} from '@/types/studio';
import { PlayerHeader } from '@/components/player/PlayerHeader';
import { CourseSidebar } from '@/components/player/CourseSidebar';
import { NotesDrawer } from '@/components/player/NotesDrawer';
import { AgyPanel } from '@/components/player/AgyPanel';
import { ConceptTab } from '@/components/player/ConceptTab';
import { PlaygroundTab } from '@/components/player/PlaygroundTab';
import { PracticeBridgeTab } from '@/components/player/PracticeBridgeTab';
import { SimulatorHub } from '@/components/simulators/SimulatorHub';

type WorkspaceTab = 'concept' | 'visualizer' | 'playground' | 'bridge';

export default function LessonPlayerPage() {
  const params = useParams<{ phaseId: string; lessonId: string }>();
  const phaseId = params.phaseId;
  const lessonId = params.lessonId;

  const [manifest, setManifest] = useState<CourseManifest | null>(null);
  const [progressMap, setProgressMap] = useState<Record<string, LessonProgress>>(
    {}
  );
  const [lesson, setLesson] = useState<LessonDetail | null>(null);
  const [noteContent, setNoteContent] = useState<string>('');
  const [agyOpen, setAgyOpen] = useState<boolean>(false);
  const [activeTab, setActiveTab] = useState<WorkspaceTab>('concept');
  const [sidebarOpen, setSidebarOpen] = useState<boolean>(true);
  const [notesOpen, setNotesOpen] = useState<boolean>(false);
  const [daemonHealth, setDaemonHealth] = useState<DaemonHealth | null>(null);
  const [error, setError] = useState<string | null>(null);

  // Poll Daemon health every 8s
  useEffect(() => {
    let mounted = true;
    const check = () => {
      fetchDaemonHealth()
        .then((h) => {
          if (mounted) setDaemonHealth(h);
        })
        .catch(() => {
          if (mounted) setDaemonHealth(null);
        });
    };
    check();
    const timer = setInterval(check, 8000);
    return () => {
      mounted = false;
      clearInterval(timer);
    };
  }, []);

  // Load Curriculum Tree & Progress
  useEffect(() => {
    fetchCurriculumBundle()
      .then((res) => {
        setManifest(res.manifest);
        const map: Record<string, LessonProgress> = {};
        for (const item of res.progress || []) {
          map[item.lessonId] = item;
        }
        setProgressMap(map);
      })
      .catch((e: Error) => setError(e.message));
  }, []);

  // Load Active Lesson Bundle & Record Last-Visited
  useEffect(() => {
    if (!phaseId || !lessonId) return;
    let active = true;
    setError(null);

    fetchLessonBundle(phaseId, lessonId)
      .then((res) => {
        if (!active) return;
        setLesson(res.lesson);
        setNoteContent(res.note?.content || '');

        setProgressMap((prev) => {
          const existing = prev[lessonId];
          const updated: LessonProgress = {
            lessonId,
            phaseId,
            completed: existing?.completed ?? false,
            quizScore: existing?.quizScore ?? 0,
            quizTotal: existing?.quizTotal ?? 0,
            lastTab: existing?.lastTab || 'concept',
          };
          saveLessonProgress(updated).catch(() => {});
          return { ...prev, [lessonId]: updated };
        });
      })
      .catch((e: Error) => {
        if (active) setError(e.message);
      });

    return () => {
      active = false;
    };
  }, [phaseId, lessonId]);

  const totalLessons = useMemo(() => {
    if (!manifest) return 0;
    return manifest.phases.reduce(
      (acc, p) => acc + p.modules.reduce((mAcc, m) => mAcc + m.lessons.length, 0),
      0
    );
  }, [manifest]);

  const completedCount = useMemo(
    () => Object.values(progressMap).filter((p) => p.completed).length,
    [progressMap]
  );

  const isCompleted = Boolean(progressMap[lessonId]?.completed);

  const persistProgress = useCallback(
    async (patch: Partial<LessonProgress>) => {
      const prev = progressMap[lessonId];
      const next: LessonProgress = {
        lessonId,
        phaseId,
        completed: patch.completed ?? prev?.completed ?? false,
        quizScore: patch.quizScore ?? prev?.quizScore ?? 0,
        quizTotal: patch.quizTotal ?? prev?.quizTotal ?? 0,
        lastTab: patch.lastTab ?? activeTab,
      };
      setProgressMap((m) => ({ ...m, [lessonId]: next }));
      try {
        await saveLessonProgress(next);
      } catch {
        // ignore transient offline error
      }
    },
    [lessonId, phaseId, progressMap, activeTab]
  );

  const switchTab = (tab: WorkspaceTab) => {
    setActiveTab(tab);
    persistProgress({ lastTab: tab });
  };

  return (
    <div className="flex h-screen flex-col overflow-hidden bg-ps-bg">
      <PlayerHeader
        sidebarOpen={sidebarOpen}
        onToggleSidebar={() => setSidebarOpen((o) => !o)}
        lesson={lesson}
        completedCount={completedCount}
        totalLessons={totalLessons}
        isLessonCompleted={isCompleted}
        onToggleComplete={() => persistProgress({ completed: !isCompleted })}
        notesOpen={notesOpen}
        onToggleNotes={() => setNotesOpen((o) => !o)}
        agyOpen={agyOpen}
        onToggleAgy={() => setAgyOpen((o) => !o)}
        daemonHealth={daemonHealth}
      />

      <div className="flex min-h-0 flex-1 overflow-hidden">
        {sidebarOpen && manifest && (
          <CourseSidebar
            manifest={manifest}
            progressMap={progressMap}
            activePhaseId={phaseId}
            activeLessonId={lessonId}
          />
        )}

        {/* Main 4-Tab Workspace */}
        <main className="flex min-w-0 flex-1 flex-col overflow-hidden">
          {/* 4-Tab Bar */}
          <div className="flex shrink-0 items-center gap-1 overflow-x-auto border-b border-ps-border bg-[#121622] px-4 pt-2 text-xs">
            {[
              {
                id: 'concept' as const,
                label: '1. Concept & Readings',
                icon: <BookOpen className="h-3.5 w-3.5" />,
              },
              {
                id: 'visualizer' as const,
                label: '2. Interactive Visualizer',
                icon: <Activity className="h-3.5 w-3.5" />,
              },
              {
                id: 'playground' as const,
                label: lesson?.summary.labId
                  ? `3. Mini-Lab Playground (${lesson.summary.labId})`
                  : '3. Mini-Lab Playground',
                icon: <Code2 className="h-3.5 w-3.5" />,
              },
              {
                id: 'bridge' as const,
                label: '4. Real-World Practice Bridge',
                icon: <Layers className="h-3.5 w-3.5" />,
              },
            ].map((t) => {
              const active = activeTab === t.id;
              return (
                <button
                  key={t.id}
                  onClick={() => switchTab(t.id)}
                  className={`flex items-center gap-2 whitespace-nowrap border-b-2 px-4 py-2.5 font-semibold transition ${
                    active
                      ? 'border-ps-accent bg-ps-surface/70 text-white'
                      : 'border-transparent text-slate-400 hover:text-slate-200'
                  }`}
                >
                  {t.icon}
                  <span>{t.label}</span>
                </button>
              );
            })}
          </div>

          {/* Tab Content Area */}
          <div className="min-h-0 flex-1 overflow-y-auto p-4 md:p-6">
            {error && (
              <div className="mb-4 rounded-xl border border-rose-500/40 bg-rose-950/30 p-4 text-xs text-rose-200">
                Daemon error: {error}. Ensure <code>make dev</code> is running.
              </div>
            )}

            {!lesson && !error && (
              <div className="animate-pulse space-y-4 p-6">
                <div className="h-7 w-1/2 rounded bg-ps-panel" />
                <div className="h-40 w-full rounded-xl bg-ps-surface" />
              </div>
            )}

            {lesson && activeTab === 'concept' && (
              <ConceptTab
                lesson={lesson}
                onQuizCompleted={(score, total) => {
                  persistProgress({
                    quizScore: score,
                    quizTotal: total,
                    completed: score === total ? true : isCompleted,
                  });
                }}
              />
            )}

            {lesson && activeTab === 'visualizer' && (
              <SimulatorHub
                simulatorId={lesson.summary.simulatorId}
                simulatorPreset={lesson.summary.simulatorPreset}
              />
            )}

            {lesson && activeTab === 'playground' && (
              <PlaygroundTab
                defaultLabId={lesson.summary.labId}
                onAllTasksPassed={() => persistProgress({ completed: true })}
              />
            )}

            {lesson && activeTab === 'bridge' && (
              <PracticeBridgeTab lesson={lesson} />
            )}
          </div>
        </main>

        {/* Right Study Notes Drawer */}
        {agyOpen && lesson && (
          <AgyPanel
            lesson={lesson}
            labId={lesson.summary.labId}
            onClose={() => setAgyOpen(false)}
            onAppendToNotes={(md) => {
              setNoteContent((prev) => prev + md);
              setNotesOpen(true);
            }}
          />
        )}

        {notesOpen && lesson && (
          <NotesDrawer
            lessonId={lesson.summary.id}
            lessonTitle={lesson.summary.title}
            content={noteContent}
            onContentChange={setNoteContent}
            onClose={() => setNotesOpen(false)}
          />
        )}
      </div>
    </div>
  );
}
