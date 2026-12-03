'use client';

import React, { useEffect, useRef, useState } from 'react';
import { EditorContent, useEditor, type Editor } from '@tiptap/react';
import StarterKit from '@tiptap/starter-kit';
import Placeholder from '@tiptap/extension-placeholder';
import TaskList from '@tiptap/extension-task-list';
import TaskItem from '@tiptap/extension-task-item';
import LinkExtension from '@tiptap/extension-link';
import { Markdown } from 'tiptap-markdown';
import {
  Bold,
  Check,
  Code,
  Columns2,
  Eye,
  FileCode,
  Heading1,
  Heading2,
  Italic,
  List,
  ListTodo,
  Maximize2,
  Minimize2,
  Quote,
  Save,
  SquareCode,
  X,
} from 'lucide-react';
import { saveLessonNote } from '@/lib/api';

type EditorViewMode = 'render' | 'split' | 'source';

interface Props {
  lessonId: string;
  lessonTitle: string;
  content: string;
  onContentChange: (nextMarkdown: string) => void;
  onClose: () => void;
}

function readEditorMarkdown(editor: Editor | null): string {
  if (!editor) return '';
  const storage = editor.storage as unknown as {
    markdown?: { getMarkdown?: () => string };
  };
  return storage.markdown?.getMarkdown ? storage.markdown.getMarkdown() : '';
}

export function NotesDrawer({
  lessonId,
  lessonTitle,
  content,
  onContentChange,
  onClose,
}: Props) {
  const [mode, setMode] = useState<EditorViewMode>('render');
  const [wide, setWide] = useState<boolean>(false);
  const [status, setStatus] = useState<'idle' | 'saving' | 'saved'>('idle');
  const [slashOpen, setSlashOpen] = useState<boolean>(false);

  const latestLessonRef = useRef<string>(lessonId);
  const saveTimerRef = useRef<ReturnType<typeof setTimeout> | null>(null);
  const internalUpdateRef = useRef<boolean>(false);

  const scheduleAutosave = (lid: string, md: string) => {
    setStatus('saving');
    if (saveTimerRef.current) clearTimeout(saveTimerRef.current);
    saveTimerRef.current = setTimeout(async () => {
      try {
        await saveLessonNote(lid, md);
        setStatus('saved');
      } catch {
        setStatus('idle');
      }
    }, 650);
  };

  const editor = useEditor({
    immediatelyRender: false,
    extensions: [
      StarterKit.configure({
        heading: { levels: [1, 2, 3] },
      }),
      Placeholder.configure({
        placeholder:
          'Type directly in MarkText Render Mode (# heading, **bold**, `code`, ``` fence, - list, [ ] task, or / for blocks)...',
      }),
      TaskList,
      TaskItem.configure({ nested: true }),
      LinkExtension.configure({ openOnClick: true }),
      Markdown.configure({
        html: false,
        transformPastedText: true,
        transformCopiedText: true,
      }),
    ],
    content,
    onUpdate: ({ editor: ed }) => {
      const md = readEditorMarkdown(ed);
      internalUpdateRef.current = true;
      onContentChange(md);
      scheduleAutosave(latestLessonRef.current, md);

      // Detect `/` at end of current paragraph line for quick MarkText block menu
      const { $from } = ed.state.selection;
      const lineText = $from.parent.textContent;
      setSlashOpen(lineText === '/');
    },
  });

  useEffect(() => {
    latestLessonRef.current = lessonId;
  }, [lessonId]);

  // Sync external updates (lesson navigation or "Save to Notes" from agy AI Mode)
  useEffect(() => {
    if (!editor) return;
    if (internalUpdateRef.current) {
      internalUpdateRef.current = false;
      return;
    }
    const currentMd = readEditorMarkdown(editor);
    if (currentMd !== content) {
      editor.commands.setContent(content || '');
    }
  }, [content, editor, lessonId]);

  useEffect(() => {
    return () => {
      if (saveTimerRef.current) clearTimeout(saveTimerRef.current);
    };
  }, []);

  const handleSourceEdit = (raw: string) => {
    onContentChange(raw);
    if (editor) {
      internalUpdateRef.current = true;
      editor.commands.setContent(raw);
    }
    scheduleAutosave(lessonId, raw);
  };

  const applySlashCommand = (action: () => void) => {
    if (!editor) return;
    const { from } = editor.state.selection;
    editor
      .chain()
      .focus()
      .deleteRange({ from: Math.max(0, from - 1), to: from })
      .run();
    action();
    setSlashOpen(false);
  };

  const handleManualSave = async () => {
    if (saveTimerRef.current) clearTimeout(saveTimerRef.current);
    setStatus('saving');
    try {
      await saveLessonNote(lessonId, content);
      setStatus('saved');
    } catch {
      setStatus('idle');
    }
  };

  return (
    <div
      className={`flex h-full shrink-0 flex-col border-l border-ps-border bg-[#111520] text-xs transition-all ${
        wide ? 'w-[620px] max-w-[90vw]' : 'w-96 max-w-[85vw]'
      }`}
    >
      {/* Header + Mode Switcher */}
      <div className="flex items-center justify-between border-b border-ps-border px-3.5 py-2.5">
        <div className="min-w-0">
          <div className="flex items-center gap-2 font-bold text-white">
            <span>MarkText Notes</span>
            <span className="rounded bg-emerald-500/15 px-1.5 py-0.5 font-mono text-[10px] text-emerald-300">
              {status === 'saving'
                ? 'Syncing...'
                : status === 'saved'
                ? 'Synced ✓'
                : 'Live .md'}
            </span>
          </div>
          <div className="truncate text-[11px] text-slate-400">
            {lessonTitle}
          </div>
        </div>

        <div className="flex items-center gap-1">
          {/* Render / Split / Source Toggle */}
          <div className="flex items-center rounded-lg border border-ps-border bg-[#0b0e15] p-0.5">
            <button
              onClick={() => setMode('render')}
              className={`flex items-center gap-1 rounded px-2 py-1 text-[11px] font-medium ${
                mode === 'render'
                  ? 'bg-ps-accent text-white'
                  : 'text-slate-400 hover:text-white'
              }`}
              title="MarkText Live Render Mode (Type directly in WYSIWYG)"
            >
              <Eye className="h-3 w-3" /> Render
            </button>
            <button
              onClick={() => {
                setMode('split');
                setWide(true);
              }}
              className={`flex items-center gap-1 rounded px-2 py-1 text-[11px] font-medium ${
                mode === 'split'
                  ? 'bg-ps-accent text-white'
                  : 'text-slate-400 hover:text-white'
              }`}
              title="Split Raw Markdown + Live Render"
            >
              <Columns2 className="h-3 w-3" /> Split
            </button>
            <button
              onClick={() => setMode('source')}
              className={`flex items-center gap-1 rounded px-2 py-1 text-[11px] font-medium ${
                mode === 'source'
                  ? 'bg-ps-accent text-white'
                  : 'text-slate-400 hover:text-white'
              }`}
              title="Raw Markdown Source"
            >
              <FileCode className="h-3 w-3" /> .md
            </button>
          </div>

          <button
            onClick={() => setWide((w) => !w)}
            className="rounded p-1.5 text-slate-400 hover:bg-ps-panel hover:text-white"
            title={wide ? 'Compact Drawer' : 'Expand Drawer'}
          >
            {wide ? (
              <Minimize2 className="h-3.5 w-3.5" />
            ) : (
              <Maximize2 className="h-3.5 w-3.5" />
            )}
          </button>

          <button
            onClick={onClose}
            className="rounded p-1.5 text-slate-400 hover:bg-ps-panel hover:text-white"
          >
            <X className="h-4 w-4" />
          </button>
        </div>
      </div>

      {/* MarkText Formatting Bar */}
      {mode !== 'source' && editor && (
        <div className="flex flex-wrap items-center gap-1 border-b border-ps-border bg-ps-surface px-2.5 py-1.5">
          <button
            onClick={() =>
              editor.chain().focus().toggleHeading({ level: 1 }).run()
            }
            className={`rounded p-1 hover:bg-ps-panel ${
              editor.isActive('heading', { level: 1 })
                ? 'bg-ps-panel text-ps-accent'
                : 'text-slate-300'
            }`}
            title="Heading 1 (# )"
          >
            <Heading1 className="h-3.5 w-3.5" />
          </button>
          <button
            onClick={() =>
              editor.chain().focus().toggleHeading({ level: 2 }).run()
            }
            className={`rounded p-1 hover:bg-ps-panel ${
              editor.isActive('heading', { level: 2 })
                ? 'bg-ps-panel text-ps-accent'
                : 'text-slate-300'
            }`}
            title="Heading 2 (## )"
          >
            <Heading2 className="h-3.5 w-3.5" />
          </button>
          <button
            onClick={() => editor.chain().focus().toggleBold().run()}
            className={`rounded p-1 hover:bg-ps-panel ${
              editor.isActive('bold')
                ? 'bg-ps-panel text-ps-accent'
                : 'text-slate-300'
            }`}
            title="Bold (**text**)"
          >
            <Bold className="h-3.5 w-3.5" />
          </button>
          <button
            onClick={() => editor.chain().focus().toggleItalic().run()}
            className={`rounded p-1 hover:bg-ps-panel ${
              editor.isActive('italic')
                ? 'bg-ps-panel text-ps-accent'
                : 'text-slate-300'
            }`}
            title="Italic (*text*)"
          >
            <Italic className="h-3.5 w-3.5" />
          </button>
          <button
            onClick={() => editor.chain().focus().toggleCode().run()}
            className={`rounded p-1 hover:bg-ps-panel ${
              editor.isActive('code')
                ? 'bg-ps-panel text-ps-accent'
                : 'text-slate-300'
            }`}
            title="Inline Code (`code`)"
          >
            <Code className="h-3.5 w-3.5" />
          </button>
          <button
            onClick={() => editor.chain().focus().toggleBulletList().run()}
            className={`rounded p-1 hover:bg-ps-panel ${
              editor.isActive('bulletList')
                ? 'bg-ps-panel text-ps-accent'
                : 'text-slate-300'
            }`}
            title="Bullet List (- )"
          >
            <List className="h-3.5 w-3.5" />
          </button>
          <button
            onClick={() => editor.chain().focus().toggleTaskList().run()}
            className={`rounded p-1 hover:bg-ps-panel ${
              editor.isActive('taskList')
                ? 'bg-ps-panel text-ps-accent'
                : 'text-slate-300'
            }`}
            title="Interactive Checklist ([ ] )"
          >
            <ListTodo className="h-3.5 w-3.5" />
          </button>
          <button
            onClick={() => editor.chain().focus().toggleBlockquote().run()}
            className={`rounded p-1 hover:bg-ps-panel ${
              editor.isActive('blockquote')
                ? 'bg-ps-panel text-ps-accent'
                : 'text-slate-300'
            }`}
            title="Callout Quote (> )"
          >
            <Quote className="h-3.5 w-3.5" />
          </button>
          <button
            onClick={() => editor.chain().focus().toggleCodeBlock().run()}
            className={`rounded p-1 hover:bg-ps-panel ${
              editor.isActive('codeBlock')
                ? 'bg-ps-panel text-ps-accent'
                : 'text-slate-300'
            }`}
            title="Fenced Code Block (```)"
          >
            <SquareCode className="h-3.5 w-3.5" />
          </button>
        </div>
      )}

      {/* Editor Body */}
      <div className="relative flex min-h-0 flex-1 overflow-hidden bg-[#0b0e15]">
        {/* `/` Slash Quick Block Menu */}
        {slashOpen && mode !== 'source' && editor && (
          <div className="absolute left-4 top-3 z-20 w-52 rounded-lg border border-ps-border bg-ps-panel p-1.5 shadow-xl">
            <div className="px-2 py-1 text-[10px] font-bold uppercase text-slate-400">
              Insert Markdown Block
            </div>
            {[
              {
                label: 'Heading 1',
                run: () => editor.chain().focus().toggleHeading({ level: 1 }).run(),
              },
              {
                label: 'Heading 2',
                run: () => editor.chain().focus().toggleHeading({ level: 2 }).run(),
              },
              {
                label: 'Task Checklist [ ]',
                run: () => editor.chain().focus().toggleTaskList().run(),
              },
              {
                label: 'Bullet List',
                run: () => editor.chain().focus().toggleBulletList().run(),
              },
              {
                label: 'Code Block ```',
                run: () => editor.chain().focus().toggleCodeBlock().run(),
              },
              {
                label: 'Callout Quote >',
                run: () => editor.chain().focus().toggleBlockquote().run(),
              },
            ].map((item) => (
              <button
                key={item.label}
                onClick={() => applySlashCommand(item.run)}
                className="flex w-full items-center rounded px-2 py-1.5 text-left text-xs text-slate-200 hover:bg-ps-accent hover:text-white"
              >
                {item.label}
              </button>
            ))}
          </div>
        )}

        {(mode === 'source' || mode === 'split') && (
          <textarea
            value={content}
            onChange={(e) => handleSourceEdit(e.target.value)}
            placeholder="# Lesson Notes&#10;- Write raw Markdown here..."
            className={`h-full resize-none bg-[#090c12] p-3.5 font-mono text-xs leading-relaxed text-cyan-100 placeholder:text-slate-600 focus:outline-none ${
              mode === 'split' ? 'w-1/2 border-r border-ps-border' : 'w-full'
            }`}
          />
        )}

        {(mode === 'render' || mode === 'split') && (
          <div
            onClick={() => editor?.commands.focus()}
            className={`marktext-editor h-full cursor-text overflow-y-auto p-4 ${
              mode === 'split' ? 'w-1/2' : 'w-full'
            }`}
          >
            <EditorContent editor={editor} />
          </div>
        )}
      </div>

      {/* Footer */}
      <div className="flex items-center justify-between border-t border-ps-border bg-ps-surface px-3.5 py-2">
        <span className="text-[10px] text-slate-400">
          Supports live Markdown shortcuts • Stored in SQLite
        </span>
        <button
          onClick={handleManualSave}
          className="flex items-center gap-1 rounded-lg bg-ps-accent px-2.5 py-1 text-[11px] font-semibold text-white hover:opacity-90"
        >
          {status === 'saved' ? (
            <>
              <Check className="h-3 w-3" /> Saved
            </>
          ) : (
            <>
              <Save className="h-3 w-3" /> Save
            </>
          )}
        </button>
      </div>
    </div>
  );
}
