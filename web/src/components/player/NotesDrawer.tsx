'use client';

import React, { useEffect, useState } from 'react';
import { Check, Save, X } from 'lucide-react';
import { saveLessonNote } from '@/lib/api';

interface Props {
  lessonId: string;
  lessonTitle: string;
  initialContent: string;
  onClose: () => void;
}

export function NotesDrawer({
  lessonId,
  lessonTitle,
  initialContent,
  onClose,
}: Props) {
  const [text, setText] = useState(initialContent);
  const [status, setStatus] = useState<'idle' | 'saving' | 'saved'>('idle');

  useEffect(() => {
    setText(initialContent);
    setStatus('idle');
  }, [lessonId, initialContent]);

  const handleSave = async () => {
    setStatus('saving');
    try {
      await saveLessonNote(lessonId, text);
      setStatus('saved');
      setTimeout(() => setStatus('idle'), 1500);
    } catch {
      setStatus('idle');
    }
  };

  return (
    <div className="flex h-full w-80 shrink-0 flex-col border-l border-ps-border bg-[#111520] p-3.5 text-xs">
      <div className="flex items-center justify-between border-b border-ps-border pb-2.5">
        <div>
          <div className="font-bold text-white">Study & Lab Notes</div>
          <div className="line-clamp-1 text-[11px] text-slate-400">
            {lessonTitle}
          </div>
        </div>
        <button
          onClick={onClose}
          className="rounded p-1 text-slate-400 hover:bg-ps-panel hover:text-white"
        >
          <X className="h-4 w-4" />
        </button>
      </div>

      <textarea
        value={text}
        onChange={(e) => setText(e.target.value)}
        placeholder="Record invariant insights, Raft race-condition edge cases, or debugging notes here (stored locally in SQLite)..."
        className="mt-3 flex-1 resize-none rounded-lg border border-ps-border bg-[#0b0e15] p-3 font-mono text-xs leading-relaxed text-slate-200 placeholder:text-slate-500 focus:border-ps-accent focus:outline-none"
      />

      <div className="mt-3 flex items-center justify-between">
        <span className="text-[11px] text-slate-500">
          Persisted to daemon/data/studio.db
        </span>
        <button
          onClick={handleSave}
          className="flex items-center gap-1.5 rounded-lg bg-ps-accent px-3 py-1.5 font-semibold text-white hover:opacity-90"
        >
          {status === 'saved' ? (
            <>
              <Check className="h-3.5 w-3.5" /> Saved
            </>
          ) : (
            <>
              <Save className="h-3.5 w-3.5" />
              {status === 'saving' ? 'Saving...' : 'Save Note'}
            </>
          )}
        </button>
      </div>
    </div>
  );
}
