"use client";

import ReactMarkdown from "react-markdown";
import remarkGfm from "remark-gfm";
import styles from "./MarkdownBody.module.css";

type Props = {
  source: string;
  className?: string;
};

function withHardLineBreaks(source: string): string {
  const parts = source.split(/(```[\s\S]*?```)/);
  return parts
    .map((part, i) => {
      if (i % 2 === 1) return part;
      return part.replace(/([^\n])\n(?!\n)/g, "$1  \n");
    })
    .join("");
}

export function MarkdownBody({ source, className }: Props) {
  const text = source.trim() ? source : "";
  if (!text) {
    return (
      <div className={`${styles.md} ${className || ""} ${styles.mdEmpty}`}>
        Preview appears as you write.
      </div>
    );
  }
  return (
    <div className={`${styles.md} ${className || ""}`}>
      <ReactMarkdown
        remarkPlugins={[remarkGfm]}
        components={{
          a: ({ href, children }) => {
            const safe =
              href &&
              (href.startsWith("https:") ||
                href.startsWith("http:") ||
                href.startsWith("mailto:"));
            if (!safe) {
              return <span>{children}</span>;
            }
            return (
              <a href={href} target="_blank" rel="noopener noreferrer">
                {children}
              </a>
            );
          },
        }}
      >
        {withHardLineBreaks(text)}
      </ReactMarkdown>
    </div>
  );
}

/** Plain-text snippet for list rows (Markdown stripped). */
export function markdownPreview(source: string, max = 72): string {
  const cleaned = source
    .replace(/```[\s\S]*?```/g, " ")
    .replace(/~~~[\s\S]*?~~~/g, " ")
    .replace(/`[^`]*`/g, (m) => m.slice(1, -1))
    .replace(/!\[[^\]]*]\([^)]*\)/g, " ")
    .replace(/\[([^\]]*)\]\([^)]*\)/g, "$1")
    .replace(/\[([^\]]*)\]\[[^\]]*\]/g, "$1")
    .replace(/^\s*\|(.+)\|\s*$/gm, (_, row: string) =>
      row.includes("---") ? " " : row.replace(/\|/g, " "),
    )
    .replace(/^#{1,6}\s+/gm, "")
    .replace(/^\s{0,3}>\s?/gm, "")
    .replace(/^\s*[-*+]\s+\[[ xX]\]\s+/gm, "")
    .replace(/^\s*[-*+]+\s+/gm, "")
    .replace(/^\s*\d+\.\s+/gm, "")
    .replace(/^\s*(?:-{3,}|\*{3,}|_{3,})\s*$/gm, " ")
    .replace(/\*\*([^*]+)\*\*/g, "$1")
    .replace(/__([^_]+)__/g, "$1")
    .replace(/~~([^~]+)~~/g, "$1")
    .replace(/\*([^*\n]+)\*/g, "$1")
    .replace(/_([^_\n]+)_/g, "$1")
    .replace(/[*_~`#]+/g, " ")
    .replace(/\s+/g, " ")
    .trim();
  if (!cleaned) return "";
  return cleaned.length > max ? `${cleaned.slice(0, max - 1)}…` : cleaned;
}
