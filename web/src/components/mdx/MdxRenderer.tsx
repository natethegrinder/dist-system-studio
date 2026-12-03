'use client';

import React, { useEffect, useState } from 'react';
import { MDXRemote, type MDXRemoteSerializeResult } from 'next-mdx-remote';
import { serialize } from 'next-mdx-remote/serialize';
import remarkGfm from 'remark-gfm';
import { ExternalLink, ShieldAlert } from 'lucide-react';

function InvariantCallout({
  title,
  children,
}: {
  title?: string;
  children: React.ReactNode;
}) {
  return (
    <div className="my-5 rounded-lg border border-amber-500/40 bg-amber-950/25 p-4">
      <div className="mb-1.5 flex items-center gap-2 text-sm font-semibold text-amber-300">
        <ShieldAlert className="h-4 w-4 text-amber-400" />
        <span>{title || 'Critical Protocol Invariant'}</span>
      </div>
      <div className="text-sm leading-relaxed text-slate-200">{children}</div>
    </div>
  );
}

const mdxComponents = {
  InvariantCallout,
  a: (props: React.AnchorHTMLAttributes<HTMLAnchorElement>) => (
    <a
      {...props}
      target="_blank"
      rel="noopener noreferrer"
      className="inline-flex items-center gap-1 font-medium text-cyan-300 underline decoration-cyan-500/50 underline-offset-2 transition hover:text-cyan-200 hover:decoration-cyan-300"
    >
      <span>{props.children}</span>
      <ExternalLink className="inline h-3 w-3 shrink-0 opacity-80" />
    </a>
  ),
  h1: (props: React.HTMLAttributes<HTMLHeadingElement>) => (
    <h1
      className="mb-4 text-2xl font-bold tracking-tight text-white"
      {...props}
    />
  ),
  h2: (props: React.HTMLAttributes<HTMLHeadingElement>) => (
    <h2
      className="mb-3 mt-7 border-b border-ps-border pb-2 text-lg font-semibold text-slate-100"
      {...props}
    />
  ),
  h3: (props: React.HTMLAttributes<HTMLHeadingElement>) => (
    <h3
      className="mb-2 mt-5 text-base font-semibold text-amber-200"
      {...props}
    />
  ),
  p: (props: React.HTMLAttributes<HTMLParagraphElement>) => (
    <p className="my-3 text-sm leading-7 text-slate-300" {...props} />
  ),
  ul: (props: React.HTMLAttributes<HTMLUListElement>) => (
    <ul className="my-3 list-disc space-y-1.5 pl-5 text-sm text-slate-300" {...props} />
  ),
  ol: (props: React.HTMLAttributes<HTMLOListElement>) => (
    <ol className="my-3 list-decimal space-y-1.5 pl-5 text-sm text-slate-300" {...props} />
  ),
  li: (props: React.HTMLAttributes<HTMLLIElement>) => (
    <li className="leading-relaxed" {...props} />
  ),
  blockquote: (props: React.HTMLAttributes<HTMLQuoteElement>) => (
    <blockquote
      className="my-4 rounded-r-lg border-l-4 border-ps-accent bg-ps-panel/80 px-4 py-2.5 text-sm text-slate-200"
      {...props}
    />
  ),
  pre: (props: React.HTMLAttributes<HTMLPreElement>) => (
    <pre
      className="my-4 overflow-x-auto rounded-lg border border-ps-border bg-[#0a0d14] p-4 font-mono text-xs leading-5 text-cyan-200"
      {...props}
    />
  ),
  code: (props: React.HTMLAttributes<HTMLElement>) => {
    const isBlock =
      typeof props.className === 'string' &&
      props.className.includes('language-');
    if (isBlock) {
      return <code {...props} />;
    }
    return (
      <code
        className="rounded bg-slate-800/90 px-1.5 py-0.5 font-mono text-xs text-pink-300"
        {...props}
      />
    );
  },
  table: (props: React.HTMLAttributes<HTMLTableElement>) => (
    <div className="my-5 overflow-x-auto rounded-lg border border-ps-border">
      <table
        className="w-full border-collapse text-left text-xs text-slate-300"
        {...props}
      />
    </div>
  ),
  thead: (props: React.HTMLAttributes<HTMLTableSectionElement>) => (
    <thead className="bg-ps-panel text-slate-100" {...props} />
  ),
  th: (props: React.HTMLAttributes<HTMLTableCellElement>) => (
    <th className="border-b border-ps-border px-3.5 py-2.5 font-semibold" {...props} />
  ),
  td: (props: React.HTMLAttributes<HTMLTableCellElement>) => (
    <td
      className="border-t border-ps-border/60 px-3.5 py-2.5 align-top leading-relaxed"
      {...props}
    />
  ),
};

export function MdxRenderer({ source }: { source: string }) {
  const [compiled, setCompiled] = useState<MDXRemoteSerializeResult | null>(
    null
  );
  const [err, setErr] = useState<string | null>(null);

  useEffect(() => {
    let active = true;
    setErr(null);
    serialize(source || '', {
      mdxOptions: {
        remarkPlugins: [remarkGfm],
      },
    })
      .then((res) => {
        if (active) setCompiled(res);
      })
      .catch((e: Error) => {
        if (active) setErr(e.message);
      });
    return () => {
      active = false;
    };
  }, [source]);

  if (err) {
    return (
      <div className="whitespace-pre-wrap rounded-lg border border-ps-border bg-ps-surface p-5 text-sm text-slate-300">
        {source}
      </div>
    );
  }

  if (!compiled) {
    return (
      <div className="animate-pulse space-y-3 py-4">
        <div className="h-6 w-2/3 rounded bg-ps-panel" />
        <div className="h-4 w-full rounded bg-ps-panel" />
        <div className="h-4 w-5/6 rounded bg-ps-panel" />
      </div>
    );
  }

  return (
    <div className="max-w-none">
      <MDXRemote {...compiled} components={mdxComponents} />
    </div>
  );
}
