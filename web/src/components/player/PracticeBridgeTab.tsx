'use client';

import React, { useState } from 'react';
import { Cloud, Cpu, Layers, Server } from 'lucide-react';
import type { LessonDetail } from '@/types/studio';
import { MdxRenderer } from '@/components/mdx/MdxRenderer';

interface Props {
  lesson: LessonDetail;
}

const DOMAIN_META: Record<
  string,
  { label: string; badgeClass: string; icon: React.ReactNode }
> = {
  kubernetes: {
    label: 'Kubernetes & etcd Control Plane',
    badgeClass: 'border-sky-500/40 bg-sky-950/30 text-sky-300',
    icon: <Server className="h-4 w-4 text-sky-400" />,
  },
  'llm-inference': {
    label: 'LLM Inference (vLLM & SGLang)',
    badgeClass: 'border-fuchsia-500/40 bg-fuchsia-950/30 text-fuchsia-300',
    icon: <Cpu className="h-4 w-4 text-fuchsia-400" />,
  },
  'cloud-storage': {
    label: 'Cloud Storage & Compute (S3 / Azure / Spark)',
    badgeClass: 'border-emerald-500/40 bg-emerald-950/30 text-emerald-300',
    icon: <Cloud className="h-4 w-4 text-emerald-400" />,
  },
};

export function PracticeBridgeTab({ lesson }: Props) {
  const [filter, setFilter] = useState<string>('all');
  const cards = lesson.meta?.bridgeCards || [];

  const visibleCards =
    filter === 'all' ? cards : cards.filter((c) => c.domain === filter);

  return (
    <div className="mx-auto max-w-5xl space-y-6 pb-12">
      {/* Domain Filter Pills */}
      <div className="flex flex-wrap items-center justify-between gap-3 rounded-xl border border-ps-border bg-ps-surface p-4">
        <div className="flex items-center gap-2 text-sm font-bold text-white">
          <Layers className="h-4 w-4 text-ps-accent" />
          <span>Production Architecture Bridge</span>
        </div>
        <div className="flex flex-wrap items-center gap-1.5 text-xs">
          {[
            { id: 'all', label: 'All Production Systems' },
            { id: 'kubernetes', label: 'Kubernetes / etcd' },
            { id: 'llm-inference', label: 'vLLM & SGLang' },
            { id: 'cloud-storage', label: 'S3 / Azure / Spark' },
          ].map((tab) => (
            <button
              key={tab.id}
              onClick={() => setFilter(tab.id)}
              className={`rounded-lg px-3 py-1.5 font-medium transition ${
                filter === tab.id
                  ? 'bg-ps-accent text-white'
                  : 'bg-ps-panel text-slate-300 hover:text-white'
              }`}
            >
              {tab.label}
            </button>
          ))}
        </div>
      </div>

      {/* Side-by-Side Production Mapping Cards */}
      {visibleCards.length > 0 && (
        <div className="grid grid-cols-1 gap-4 md:grid-cols-3">
          {visibleCards.map((card, i) => {
            const info = DOMAIN_META[card.domain] || DOMAIN_META.kubernetes;
            return (
              <div
                key={`${card.domain}-${i}`}
                className="flex flex-col justify-between rounded-xl border border-ps-border bg-ps-surface p-5"
              >
                <div>
                  <div
                    className={`inline-flex items-center gap-1.5 rounded-full border px-2.5 py-1 text-[11px] font-semibold ${info.badgeClass}`}
                  >
                    {info.icon}
                    <span>{info.label}</span>
                  </div>
                  <h3 className="mt-3 text-base font-bold text-white">
                    {card.title}
                  </h3>
                  <div className="mt-1 font-mono text-[11px] text-amber-300">
                    {card.systems}
                  </div>
                  <p className="mt-2.5 text-xs leading-relaxed text-slate-300">
                    {card.coreMapping}
                  </p>
                </div>

                {card.keyTakeaways && card.keyTakeaways.length > 0 && (
                  <ul className="mt-4 space-y-1.5 border-t border-ps-border/70 pt-3 text-[11px] text-slate-300">
                    {card.keyTakeaways.map((tk, idx) => (
                      <li key={idx} className="flex items-start gap-1.5">
                        <span className="mt-1 h-1.5 w-1.5 shrink-0 rounded-full bg-ps-accent" />
                        <span>{tk}</span>
                      </li>
                    ))}
                  </ul>
                )}
              </div>
            );
          })}
        </div>
      )}

      {/* Detailed Production Engineering MDX Breakdown */}
      {lesson.bridgeMdx && (
        <div className="rounded-xl border border-ps-border bg-ps-surface p-6 md:p-8">
          <MdxRenderer source={lesson.bridgeMdx} />
        </div>
      )}
    </div>
  );
}
