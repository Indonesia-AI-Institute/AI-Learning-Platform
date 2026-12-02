"use client"

import * as React from "react"
import { Prism as SyntaxHighlighter } from "react-syntax-highlighter"
import { oneDark } from "react-syntax-highlighter/dist/esm/styles/prism"

import { cn } from "@/lib/utils"

type CopyState = "idle" | "copied" | "failed"

const COPY_LABEL: Record<CopyState, string> = {
  idle: "Copy",
  copied: "Copied",
  failed: "Copy failed",
}

// Fenced code in tutor chat: dark plum surface with a language bar, so code
// stands apart from prose. Token colors come from oneDark; the surface, base
// text color and font come from the design system.
function CodeBlock({
  code,
  language,
  className,
}: {
  code: string
  language?: string
  className?: string
}) {
  const [copyState, setCopyState] = React.useState<CopyState>("idle")

  React.useEffect(() => {
    if (copyState === "idle") return
    const timer = setTimeout(() => setCopyState("idle"), 2000)
    return () => clearTimeout(timer)
  }, [copyState])

  const handleCopy = async () => {
    try {
      // navigator.clipboard only exists in secure contexts (https, localhost).
      await navigator.clipboard.writeText(code)
      setCopyState("copied")
    } catch {
      setCopyState("failed")
    }
  }

  return (
    <div
      data-slot="code-block"
      className={cn(
        "overflow-hidden rounded-md bg-code font-mono text-code-foreground",
        className
      )}
    >
      <div className="flex items-center justify-between bg-code-header px-2.5 py-[5px] text-2xs text-code-label">
        <span>{language ?? "text"}</span>
        <button
          type="button"
          onClick={handleCopy}
          className="rounded-sm border border-code-border px-2 py-0.5 text-code-foreground transition-colors hover:bg-code-border/40"
        >
          <span aria-live="polite">{COPY_LABEL[copyState]}</span>
        </button>
      </div>
      <SyntaxHighlighter
        style={oneDark}
        language={language ?? "text"}
        PreTag="pre"
        customStyle={{
          margin: 0,
          padding: "10px 12px",
          background: "transparent",
          color: "inherit",
          fontFamily: "inherit",
          fontSize: "12px",
          lineHeight: 1.6,
        }}
        codeTagProps={{ style: { fontFamily: "inherit", background: "transparent" } }}
      >
        {code}
      </SyntaxHighlighter>
    </div>
  )
}

export { CodeBlock }
