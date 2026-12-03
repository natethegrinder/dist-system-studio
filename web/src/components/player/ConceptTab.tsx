'use client';

import React, { useEffect, useState } from 'react';
import {
  BookMarked,
  CheckCircle2,
  ExternalLink,
  FileText,
  HelpCircle,
  ShieldCheck,
  XCircle,
} from 'lucide-react';
import type { LessonDetail } from '@/types/studio';
import { MdxRenderer } from '@/components/mdx/MdxRenderer';

interface Props {
  lesson: LessonDetail;
  onQuizCompleted: (score: number, total: number) => void;
}

export function ConceptTab({ lesson, onQuizCompleted }: Props) {
  const [selected, setSelected] = useState<Record<string, number>>({});
  const [submitted, setSubmitted] = useState<boolean>(false);

  useEffect(() => {
    setSelected({});
    setSubmitted(false);
  }, [lesson.summary.id]);

  const quiz = lesson.meta?.quiz || [];
  const readings = lesson.meta?.readings || [];

  const handleCheckQuiz = () => {
    setSubmitted(true);
    let score = 0;
    for (const q of quiz) {
      if (selected[q.id] === q.answerIndex) score++;
    }
    onQuizCompleted(score, quiz.length);
  };

  return (
    <div className="mx-auto max-w-4xl space-y-6 pb-12">
      {/* Paper Reference, Clickable Reading Links & Core Invariants */}
      <div className="rounded-xl border border-ps-border bg-ps-surface p-5 space-y-5">
        <div className="flex flex-wrap items-center justify-between gap-2">
          {lesson.summary.paperRef && (
            <div className="inline-flex items-center gap-1.5 rounded-full border border-ps-accent/40 bg-ps-accent/10 px-3 py-1 text-xs font-medium text-amber-200">
              <BookMarked className="h-3.5 w-3.5 text-ps-accent" />
              <span>{lesson.summary.paperRef}</span>
            </div>
          )}
        </div>

        {/* Clickable Primary & Production Reading Links */}
        {readings.length > 0 && (
          <div>
            <div className="mb-2.5 flex items-center gap-1.5 text-xs font-bold uppercase tracking-wider text-cyan-300">
              <FileText className="h-4 w-4" />
              Source Papers, MIT Notes & Spec Links
            </div>
            <div className="grid grid-cols-1 gap-2.5 md:grid-cols-2">
              {readings.map((r, i) => {
                const badgeColor =
                  r.category === 'mit-paper'
                    ? 'bg-amber-500/20 text-amber-300 border-amber-500/30'
                    : r.category === 'mit-lecture'
                    ? 'bg-sky-500/20 text-sky-300 border-sky-500/30'
                    : 'bg-fuchsia-500/20 text-fuchsia-300 border-fuchsia-500/30';
                return (
                  <a
                    key={`${r.url}-${i}`}
                    href={r.url}
                    target="_blank"
                    rel="noopener noreferrer"
                    className="group flex flex-col justify-between rounded-lg border border-ps-border bg-[#0d111a] p-3 transition hover:border-cyan-400/70 hover:bg-[#111726]"
                  >
                    <div>
                      <div className="flex items-center justify-between gap-2">
                        <span
                          className={`rounded border px-1.5 py-0.5 text-[10px] font-semibold ${badgeColor}`}
                        >
                          {r.venue || 'Reading'}
                        </span>
                        <ExternalLink className="h-3.5 w-3.5 shrink-0 text-slate-400 transition group-hover:text-cyan-300" />
                      </div>
                      <div className="mt-2 text-xs font-semibold leading-snug text-slate-100 group-hover:text-cyan-200">
                        {r.title}
                      </div>
                    </div>
                    <div className="mt-2 truncate font-mono text-[10px] text-slate-400">
                      {r.url}
                    </div>
                  </a>
                );
              })}
            </div>
          </div>
        )}

        {/* Core Invariants */}
        {lesson.meta?.invariants && lesson.meta.invariants.length > 0 && (
          <div>
            <div className="mb-2.5 flex items-center gap-1.5 text-xs font-bold uppercase tracking-wider text-emerald-300">
              <ShieldCheck className="h-4 w-4" />
              Core Protocol Invariants
            </div>
            <div className="grid gap-2">
              {lesson.meta.invariants.map((inv, idx) => (
                <div
                  key={idx}
                  className="rounded-lg border border-ps-border/80 bg-[#0d111a] px-3.5 py-2.5 text-xs leading-relaxed text-slate-200"
                >
                  {inv}
                </div>
              ))}
            </div>
          </div>
        )}
      </div>

      {/* Main MDX Reading Content */}
      <div className="rounded-xl border border-ps-border bg-ps-surface p-6 md:p-8">
        <MdxRenderer source={lesson.conceptMdx} />
      </div>

      {/* Pluralsight-Style Skill Check Quiz */}
      {quiz.length > 0 && (
        <div className="rounded-xl border border-ps-border bg-ps-surface p-6">
          <div className="mb-4 flex items-center justify-between">
            <div className="flex items-center gap-2">
              <HelpCircle className="h-5 w-5 text-ps-accent" />
              <h3 className="text-base font-bold text-white">
                Lesson Skill Check ({quiz.length}{' '}
                {quiz.length === 1 ? 'Question' : 'Questions'})
              </h3>
            </div>
            {submitted && (
              <span className="rounded-full bg-emerald-500/20 px-3 py-1 font-mono text-xs font-semibold text-emerald-300">
                Score:{' '}
                {quiz.filter((q) => selected[q.id] === q.answerIndex).length}/
                {quiz.length}
              </span>
            )}
          </div>

          <div className="space-y-5">
            {quiz.map((q, qi) => {
              const userChoice = selected[q.id];
              const isCorrect = userChoice === q.answerIndex;
              return (
                <div
                  key={q.id}
                  className="rounded-lg border border-ps-border bg-[#0e121c] p-4"
                >
                  <div className="mb-3 text-sm font-semibold text-slate-100">
                    {qi + 1}. {q.question}
                  </div>
                  <div className="space-y-2">
                    {q.options.map((opt, oi) => {
                      const chosen = userChoice === oi;
                      let style =
                        'border-ps-border bg-ps-surface/70 text-slate-300 hover:border-slate-500';
                      if (submitted) {
                        if (oi === q.answerIndex) {
                          style =
                            'border-emerald-500/70 bg-emerald-950/40 text-emerald-200';
                        } else if (chosen) {
                          style =
                            'border-rose-500/70 bg-rose-950/40 text-rose-200';
                        }
                      } else if (chosen) {
                        style = 'border-ps-accent bg-ps-accent/15 text-white';
                      }

                      return (
                        <button
                          key={oi}
                          onClick={() => {
                            if (!submitted) {
                              setSelected((prev) => ({ ...prev, [q.id]: oi }));
                            }
                          }}
                          className={`flex w-full items-start gap-2.5 rounded-lg border px-3.5 py-2.5 text-left text-xs transition ${style}`}
                        >
                          <span className="mt-0.5 font-mono font-bold">
                            {String.fromCharCode(65 + oi)}.
                          </span>
                          <span className="flex-1 leading-relaxed">{opt}</span>
                          {submitted && oi === q.answerIndex && (
                            <CheckCircle2 className="h-4 w-4 shrink-0 text-emerald-400" />
                          )}
                          {submitted && chosen && oi !== q.answerIndex && (
                            <XCircle className="h-4 w-4 shrink-0 text-rose-400" />
                          )}
                        </button>
                      );
                    })}
                  </div>

                  {submitted && (
                    <div
                      className={`mt-3 rounded-lg px-3.5 py-2.5 text-xs leading-relaxed ${
                        isCorrect
                          ? 'bg-emerald-950/30 text-emerald-200'
                          : 'bg-amber-950/30 text-amber-200'
                      }`}
                    >
                      <span className="font-bold">Explanation: </span>
                      {q.explanation}
                    </div>
                  )}
                </div>
              );
            })}
          </div>

          <div className="mt-4 flex items-center gap-3">
            {!submitted ? (
              <button
                onClick={handleCheckQuiz}
                disabled={Object.keys(selected).length < quiz.length}
                className="rounded-lg bg-gradient-to-r from-ps-accent to-ps-pink px-4 py-2 text-xs font-bold text-white disabled:opacity-40"
              >
                Check Answers & Record Mastery
              </button>
            ) : (
              <button
                onClick={() => {
                  setSubmitted(false);
                  setSelected({});
                }}
                className="rounded-lg border border-ps-border bg-ps-panel px-4 py-2 text-xs font-semibold text-slate-200 hover:text-white"
              >
                Retake Skill Check
              </button>
            )}
          </div>
        </div>
      )}
    </div>
  );
}
