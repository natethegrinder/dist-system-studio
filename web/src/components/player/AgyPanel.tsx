'use client';

import React, { useCallback, useEffect, useRef, useState } from 'react';
import {
  Bot,
  FilePlus2,
  Loader2,
  Plus,
  Send,
  Square,
  Trash2,
  Wrench,
  X,
} from 'lucide-react';
import {
  createAgySession,
  deleteAgySession,
  fetchAgySessionDetail,
  fetchAgySessions,
  fetchAgyStatus,
  startAgyChatWebSocket,
} from '@/lib/api';
import type {
  AgyMessage,
  AgySession,
  AgyStatus,
  AgyToolEvent,
  LessonDetail,
} from '@/types/studio';
import { MdxRenderer } from '@/components/mdx/MdxRenderer';

interface Props {
  lesson: LessonDetail;
  labId?: string;
  onClose: () => void;
  onAppendToNotes: (markdown: string) => void;
}

export function AgyPanel({ lesson, labId, onClose, onAppendToNotes }: Props) {
  const lessonId = lesson.summary.id;
  const [status, setStatus] = useState<AgyStatus | null>(null);
  const [sessions, setSessions] = useState<AgySession[]>([]);
  const [activeId, setActiveId] = useState<string>('');
  const [messages, setMessages] = useState<AgyMessage[]>([]);
  const [model, setModel] = useState<string>('');
  const [effort, setEffort] = useState<string>('medium');
  const [input, setInput] = useState<string>('');
  const [includeContext, setIncludeContext] = useState<boolean>(true);
  const [streaming, setStreaming] = useState<boolean>(false);
  const [streamText, setStreamText] = useState<string>('');
  const [tools, setTools] = useState<AgyToolEvent[]>([]);
  const [error, setError] = useState<string>('');

  const wsRef = useRef<WebSocket | null>(null);
  const endRef = useRef<HTMLDivElement | null>(null);

  const loadSession = useCallback(async (id: string) => {
    const detail = await fetchAgySessionDetail(id);
    setActiveId(id);
    setMessages(detail.messages || []);
    setModel(detail.session.model || '');
    setEffort(detail.session.effort || 'medium');
  }, []);

  const newSession = useCallback(async () => {
    const res = await createAgySession({
      lessonId,
      title: `${lesson.summary.title.slice(0, 40)}`,
      model,
      effort,
    });
    setSessions((prev) => [res.session, ...prev]);
    setActiveId(res.session.id);
    setMessages([]);
    return res.session.id;
  }, [lessonId, lesson.summary.title, model, effort]);

  useEffect(() => {
    let alive = true;
    fetchAgyStatus()
      .then((s) => alive && setStatus(s))
      .catch(() => alive && setStatus({ available: false, models: [], error: 'Daemon offline' }));
    fetchAgySessions(lessonId)
      .then((r) => {
        if (!alive) return;
        setSessions(r.sessions);
        if (r.sessions[0]) loadSession(r.sessions[0].id).catch(() => {});
        else {
          setActiveId('');
          setMessages([]);
        }
      })
      .catch(() => {});
    return () => {
      alive = false;
      wsRef.current?.close();
    };
  }, [lessonId, loadSession]);

  useEffect(() => {
    endRef.current?.scrollIntoView({ behavior: 'smooth' });
  }, [messages, streamText]);

  const buildContext = () =>
    [
      `Lesson: ${lesson.summary.title} (${lesson.phaseTitle})`,
      lesson.summary.paperRef ? `Reading: ${lesson.summary.paperRef}` : '',
      labId ? `Active mini-lab: ${labId} (workspace is your cwd)` : '',
      lesson.meta?.invariants?.length
        ? `Invariants:\n- ${lesson.meta.invariants.join('\n- ')}`
        : '',
    ]
      .filter(Boolean)
      .join('\n');

  const send = async () => {
    const prompt = input.trim();
    if (!prompt || streaming) return;
    setError('');
    setInput('');
    setStreaming(true);
    setStreamText('');
    setTools([]);

    let sid = activeId;
    try {
      if (!sid) sid = await newSession();
    } catch (e) {
      setStreaming(false);
      setError(String(e));
      return;
    }

    wsRef.current = startAgyChatWebSocket({
      sessionId: sid,
      prompt,
      contextNote: includeContext ? buildContext() : '',
      model,
      effort,
      labId,
      onUserSaved: (m) => setMessages((prev) => [...prev, m]),
      onDelta: (d) => setStreamText((prev) => prev + d),
      onTool: (t) =>
        setTools((prev) => {
          const rest = prev.filter(
            (x) => !(x.toolName === t.toolName && x.state === 'ACTIVE')
          );
          return [...rest, t];
        }),
      onComplete: ({ message }) => {
        setMessages((prev) => [...prev, message]);
        setStreamText('');
        setStreaming(false);
        fetchAgySessions(lessonId)
          .then((r) => setSessions(r.sessions))
          .catch(() => {});
      },
      onError: (msg) => {
        setError(msg);
        setStreaming(false);
        setStreamText('');
      },
    });
  };

  const stop = () => {
    wsRef.current?.close();
    setStreaming(false);
    setStreamText('');
  };

  const removeSession = async (id: string) => {
    await deleteAgySession(id);
    const rest = sessions.filter((s) => s.id !== id);
    setSessions(rest);
    if (id === activeId) {
      if (rest[0]) await loadSession(rest[0].id);
      else {
        setActiveId('');
        setMessages([]);
      }
    }
  };

  return (
    <div className="flex h-full w-[420px] max-w-[90vw] shrink-0 flex-col border-l border-ps-border bg-[#111520] text-xs">
      <div className="flex items-center justify-between border-b border-ps-border px-3.5 py-2.5">
        <div className="flex items-center gap-2 font-bold text-white">
          <Bot className="h-4 w-4 text-ps-accent" />
          AI Mode · agy
          <span
            className={`rounded px-1.5 py-0.5 font-mono text-[10px] ${
              status?.available
                ? 'bg-emerald-500/15 text-emerald-300'
                : 'bg-rose-500/15 text-rose-300'
            }`}
          >
            {status ? (status.available ? 'local' : 'not found') : '...'}
          </span>
        </div>
        <button
          onClick={onClose}
          className="rounded p-1.5 text-slate-400 hover:bg-ps-panel hover:text-white"
        >
          <X className="h-4 w-4" />
        </button>
      </div>

      {/* Session bar */}
      <div className="flex items-center gap-1.5 border-b border-ps-border bg-ps-surface px-2.5 py-2">
        <select
          value={activeId}
          onChange={(e) => e.target.value && loadSession(e.target.value)}
          className="min-w-0 flex-1 rounded-lg border border-ps-border bg-[#0b0e15] px-2 py-1.5 text-slate-200"
        >
          {sessions.length === 0 && <option value="">No sessions yet</option>}
          {sessions.map((s) => (
            <option key={s.id} value={s.id}>
              {s.title} · {s.id.slice(-4)}
            </option>
          ))}
        </select>
        <button
          onClick={() => newSession().catch((e) => setError(String(e)))}
          className="rounded-lg border border-ps-border bg-ps-panel p-1.5 text-slate-200 hover:border-ps-accent"
          title="New session"
        >
          <Plus className="h-3.5 w-3.5" />
        </button>
        {activeId && (
          <button
            onClick={() => removeSession(activeId)}
            className="rounded-lg border border-ps-border bg-ps-panel p-1.5 text-rose-300 hover:border-rose-400"
            title="Delete session"
          >
            <Trash2 className="h-3.5 w-3.5" />
          </button>
        )}
      </div>

      {/* Model / effort */}
      <div className="flex items-center gap-1.5 border-b border-ps-border px-2.5 py-2">
        <select
          value={model}
          onChange={(e) => setModel(e.target.value)}
          className="min-w-0 flex-1 rounded-lg border border-ps-border bg-[#0b0e15] px-2 py-1.5 text-slate-200"
        >
          <option value="">Default model</option>
          {(status?.models || []).map((m) => (
            <option key={m.id} value={m.id}>
              {m.label}
            </option>
          ))}
        </select>
        <select
          value={effort}
          onChange={(e) => setEffort(e.target.value)}
          className="rounded-lg border border-ps-border bg-[#0b0e15] px-2 py-1.5 text-slate-200"
        >
          {['low', 'medium', 'high', 'xhigh', 'max'].map((e) => (
            <option key={e} value={e}>
              {e}
            </option>
          ))}
        </select>
      </div>

      {/* Transcript */}
      <div className="min-h-0 flex-1 space-y-3 overflow-y-auto p-3">
        {status && !status.available && (
          <div className="rounded-lg border border-rose-500/40 bg-rose-950/30 p-3 text-rose-200">
            {status.error || 'agy not found.'} Install/authenticate agy, or set{' '}
            <code>AGY_BIN</code> before starting the daemon.
          </div>
        )}
        {messages.length === 0 && !streaming && (
          <div className="rounded-lg border border-ps-border bg-ps-surface p-3 text-slate-400">
            Ask agy about this lesson. Each session keeps its own resumable agy
            conversation. The lesson title, reading and invariants are attached
            as context.
          </div>
        )}
        {messages.map((m) => (
          <div
            key={m.id}
            className={`rounded-lg border p-3 ${
              m.role === 'user'
                ? 'border-ps-accent/40 bg-ps-accent/10 text-slate-100'
                : 'border-ps-border bg-[#0d111a] text-slate-200'
            }`}
          >
            <div className="mb-1 flex items-center justify-between text-[10px] font-bold uppercase tracking-wider text-slate-400">
              <span>{m.role === 'user' ? 'You' : 'agy'}</span>
              {m.role === 'assistant' && (
                <button
                  onClick={() =>
                    onAppendToNotes(`\n\n> **agy:** ${m.content.trim().replace(/\n/g, '\n> ')}\n`)
                  }
                  className="flex items-center gap-1 rounded px-1.5 py-0.5 normal-case text-cyan-300 hover:bg-ps-panel"
                  title="Append to lesson notes"
                >
                  <FilePlus2 className="h-3 w-3" /> to Notes
                </button>
              )}
            </div>
            {m.role === 'assistant' ? (
              <MdxRenderer source={escapeMdx(m.content)} />
            ) : (
              <div className="whitespace-pre-wrap">{m.content}</div>
            )}
          </div>
        ))}
        {streaming && (
          <div className="rounded-lg border border-ps-border bg-[#0d111a] p-3 text-slate-200">
            <div className="mb-1 flex items-center gap-1.5 text-[10px] font-bold uppercase tracking-wider text-slate-400">
              <Loader2 className="h-3 w-3 animate-spin text-ps-accent" /> agy
              is working
            </div>
            {tools.length > 0 && (
              <div className="mb-2 flex flex-wrap gap-1">
                {tools.map((t, i) => (
                  <span
                    key={i}
                    className="flex items-center gap-1 rounded bg-slate-800 px-1.5 py-0.5 font-mono text-[10px] text-amber-200"
                  >
                    <Wrench className="h-2.5 w-2.5" />
                    {t.toolName}
                    {t.state === 'DONE' ? ' ✓' : '…'}
                  </span>
                ))}
              </div>
            )}
            <div className="whitespace-pre-wrap">{streamText}</div>
          </div>
        )}
        {error && (
          <div className="rounded-lg border border-rose-500/40 bg-rose-950/30 p-3 text-rose-200">
            {error}
          </div>
        )}
        <div ref={endRef} />
      </div>

      {/* Composer */}
      <div className="border-t border-ps-border bg-ps-surface p-2.5">
        <label className="mb-1.5 flex cursor-pointer items-center gap-1.5 text-[11px] text-slate-400">
          <input
            type="checkbox"
            checked={includeContext}
            onChange={(e) => setIncludeContext(e.target.checked)}
            className="accent-ps-accent"
          />
          Attach lesson context{labId ? ` + ${labId} workspace` : ''}
        </label>
        <div className="flex items-end gap-2">
          <textarea
            value={input}
            onChange={(e) => setInput(e.target.value)}
            onKeyDown={(e) => {
              if (e.key === 'Enter' && (e.metaKey || e.ctrlKey)) {
                e.preventDefault();
                send();
              }
            }}
            rows={3}
            placeholder="Prompt agy… (⌘/Ctrl+Enter to send)"
            className="min-w-0 flex-1 resize-none rounded-lg border border-ps-border bg-[#0b0e15] p-2.5 text-xs text-slate-200 placeholder:text-slate-500 focus:border-ps-accent focus:outline-none"
          />
          {streaming ? (
            <button
              onClick={stop}
              className="rounded-lg bg-rose-600 p-2.5 text-white hover:bg-rose-500"
              title="Stop"
            >
              <Square className="h-4 w-4" />
            </button>
          ) : (
            <button
              onClick={send}
              disabled={!input.trim() || !status?.available}
              className="rounded-lg bg-gradient-to-r from-ps-accent to-ps-pink p-2.5 text-white disabled:opacity-40"
              title="Send to agy"
            >
              <Send className="h-4 w-4" />
            </button>
          )}
        </div>
      </div>
    </div>
  );
}

// Model output is Markdown, not MDX: neutralise JSX-significant characters outside code.
function escapeMdx(md: string): string {
  const parts = md.split(/(```[\s\S]*?```|`[^`\n]*`)/g);
  return parts
    .map((p, i) => (i % 2 === 1 ? p : p.replace(/</g, '&lt;').replace(/\{/g, '&#123;')))
    .join('');
}
