"use client";

import ReactMarkdown, { type Components } from "react-markdown";
import remarkGfm from "remark-gfm";
import remarkMath from "remark-math";
import rehypeKatex from "rehype-katex";
import { CodeBlock } from "@/components/ui/code-block";
import { normalizeMaths } from "@/lib/chatStream";
import "katex/dist/katex.min.css";

const components: Components = {
  // CodeBlock renders its own <pre>; don't wrap it in a second one.
  pre: ({ children }) => <>{children}</>,
  code({ className, children }) {
    const text = String(children);
    const language = /language-(\w+)/.exec(className || "")?.[1];
    // Fenced blocks always end in a newline; CommonMark turns line breaks in
    // inline code into spaces. This also catches fences with no language.
    if (!language && !text.includes("\n")) {
      return (
        <code className="rounded-xs bg-muted px-[5px] py-px font-mono text-xs">
          {children}
        </code>
      );
    }
    return <CodeBlock code={text.replace(/\n$/, "")} language={language} />;
  },
  h1: ({ children }) => <h1 className="text-lg font-semibold tracking-[-0.01em]">{children}</h1>,
  h2: ({ children }) => <h2 className="text-base font-semibold tracking-[-0.01em]">{children}</h2>,
  h3: ({ children }) => <h3 className="text-sm font-semibold">{children}</h3>,
  strong: ({ children }) => <strong className="font-semibold">{children}</strong>,
  ul: ({ children }) => <ul className="list-disc space-y-0.5 pl-5">{children}</ul>,
  ol: ({ children }) => <ol className="list-decimal space-y-0.5 pl-5">{children}</ol>,
  blockquote: ({ children }) => (
    <blockquote className="border-l-2 border-accent-strong pl-3 text-ink-subtle">
      {children}
    </blockquote>
  ),
  a: ({ href, children }) => (
    <a
      href={href}
      className="font-semibold text-primary underline-offset-2 hover:underline"
      target="_blank"
      rel="noopener noreferrer"
    >
      {children}
    </a>
  ),
  table: ({ children }) => (
    <div className="overflow-x-auto rounded-md border border-border">
      <table className="w-full border-collapse text-xs">{children}</table>
    </div>
  ),
  th: ({ children }) => (
    <th className="type-label border-b border-border bg-background px-3 py-1.5 text-left font-normal">
      {children}
    </th>
  ),
  td: ({ children }) => (
    <td className="border-b border-border px-3 py-1.5 text-ink-body">{children}</td>
  ),
};

// Tutor replies: inline code, bold, lists, tables, math and fenced code blocks.
export function MarkdownContent({ content }: { content: string }) {
  return (
    <div className="flex min-w-0 flex-col gap-2.5 leading-[1.55]">
      <ReactMarkdown
        remarkPlugins={[remarkGfm, remarkMath]}
        rehypePlugins={[rehypeKatex]}
        components={components}
      >
        {normalizeMaths(content)}
      </ReactMarkdown>
    </div>
  );
}
