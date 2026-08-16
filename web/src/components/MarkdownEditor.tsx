"use client";

import {
  forwardRef,
  useCallback,
  useImperativeHandle,
  type ReactNode,
} from "react";
import { EditorContent, useEditor } from "@tiptap/react";
import StarterKit from "@tiptap/starter-kit";
import Placeholder from "@tiptap/extension-placeholder";
import Link from "@tiptap/extension-link";
import TaskList from "@tiptap/extension-task-list";
import TaskItem from "@tiptap/extension-task-item";
import Table from "@tiptap/extension-table";
import TableRow from "@tiptap/extension-table-row";
import TableCell from "@tiptap/extension-table-cell";
import TableHeader from "@tiptap/extension-table-header";
import { Markdown } from "tiptap-markdown";
import type { MdCommand } from "@/lib/mdFormat";
import styles from "./MarkdownEditor.module.css";

export type MarkdownEditorHandle = {
  focus: () => void;
};

type Props = {
  value: string;
  onChange: (next: string) => void;
  placeholder?: string;
  id?: string;
  header?: ReactNode;
  dir?: "ltr" | "rtl";
};

type Tool = {
  cmd: MdCommand;
  label: string;
  shortcut?: string;
  icon: ReactNode;
};

const TOOLS: { items: Tool[]; key: string }[] = [
  {
    key: "head",
    items: [
      { cmd: "h1", label: "Heading 1", icon: <TextMark text="H1" /> },
      { cmd: "h2", label: "Heading 2", icon: <TextMark text="H2" /> },
      { cmd: "h3", label: "Heading 3", icon: <TextMark text="H3" /> },
    ],
  },
  {
    key: "inline",
    items: [
      {
        cmd: "bold",
        label: "Bold",
        shortcut: "b",
        icon: <TextMark text="B" weight />,
      },
      {
        cmd: "italic",
        label: "Italic",
        shortcut: "i",
        icon: <TextMark text="I" italic />,
      },
      {
        cmd: "strike",
        label: "Strikethrough",
        icon: <TextMark text="S" strike />,
      },
      { cmd: "code", label: "Inline code", icon: <CodeIcon /> },
    ],
  },
  {
    key: "blocks",
    items: [
      { cmd: "quote", label: "Quote", icon: <QuoteIcon /> },
      { cmd: "ul", label: "Bullet list", icon: <UlIcon /> },
      { cmd: "ol", label: "Numbered list", icon: <OlIcon /> },
      { cmd: "task", label: "Task list", icon: <TaskIcon /> },
    ],
  },
  {
    key: "insert",
    items: [
      { cmd: "link", label: "Link", shortcut: "k", icon: <LinkIcon /> },
      { cmd: "codeblock", label: "Code block", icon: <BlockIcon /> },
      { cmd: "table", label: "Table", icon: <TableIcon /> },
      { cmd: "hr", label: "Divider", icon: <HrIcon /> },
    ],
  },
];

export const MarkdownEditor = forwardRef<MarkdownEditorHandle, Props>(
  function MarkdownEditor(
    {
      value,
      onChange,
      placeholder = "Start writing…",
      id = "note-body",
      header,
      dir = "ltr",
    },
    ref,
  ) {
    const editor = useEditor({
      immediatelyRender: false,
      extensions: [
        StarterKit.configure({
          heading: { levels: [1, 2, 3] },
        }),
        Placeholder.configure({ placeholder }),
        Link.configure({
          openOnClick: false,
          autolink: true,
          HTMLAttributes: { rel: "noopener noreferrer", target: "_blank" },
        }),
        TaskList,
        TaskItem.configure({ nested: true }),
        Table.configure({ resizable: false }),
        TableRow,
        TableHeader,
        TableCell,
        Markdown.configure({
          html: false,
          tightLists: true,
          bulletListMarker: "-",
          breaks: true,
          transformPastedText: true,
          transformCopiedText: true,
        }),
      ],
      content: value,
      editorProps: {
        attributes: {
          id,
          class: `tiptap ${styles.prose}`,
          role: "textbox",
          "aria-label": "Note body",
          "aria-multiline": "true",
        },
      },
      onUpdate: ({ editor: ed }) => {
        onChange(ed.storage.markdown.getMarkdown());
      },
    });

    useImperativeHandle(
      ref,
      () => ({
        focus: () => {
          editor?.commands.focus("end");
        },
      }),
      [editor],
    );

    const run = useCallback(
      (command: MdCommand) => {
        if (!editor) return;
        const chain = editor.chain().focus();
        switch (command) {
          case "bold":
            chain.toggleBold().run();
            break;
          case "italic":
            chain.toggleItalic().run();
            break;
          case "strike":
            chain.toggleStrike().run();
            break;
          case "code":
            chain.toggleCode().run();
            break;
          case "codeblock":
            chain.toggleCodeBlock().run();
            break;
          case "h1":
            chain.toggleHeading({ level: 1 }).run();
            break;
          case "h2":
            chain.toggleHeading({ level: 2 }).run();
            break;
          case "h3":
            chain.toggleHeading({ level: 3 }).run();
            break;
          case "quote":
            chain.toggleBlockquote().run();
            break;
          case "ul":
            chain.toggleBulletList().run();
            break;
          case "ol":
            chain.toggleOrderedList().run();
            break;
          case "task":
            chain.toggleTaskList().run();
            break;
          case "hr":
            chain.setHorizontalRule().run();
            break;
          case "table":
            chain
              .insertTable({ rows: 2, cols: 2, withHeaderRow: true })
              .run();
            break;
          case "link": {
            const prev = editor.getAttributes("link").href as string | undefined;
            const typed = window.prompt("Link URL", prev || "https://");
            if (typed == null) return;
            const href = typed.trim();
            if (!href) {
              editor.chain().focus().unsetLink().run();
              return;
            }
            editor.chain().focus().setLink({ href }).run();
            break;
          }
          default:
            break;
        }
      },
      [editor],
    );

    const active = (cmd: MdCommand): boolean => {
      if (!editor) return false;
      switch (cmd) {
        case "bold":
          return editor.isActive("bold");
        case "italic":
          return editor.isActive("italic");
        case "strike":
          return editor.isActive("strike");
        case "code":
          return editor.isActive("code");
        case "codeblock":
          return editor.isActive("codeBlock");
        case "h1":
          return editor.isActive("heading", { level: 1 });
        case "h2":
          return editor.isActive("heading", { level: 2 });
        case "h3":
          return editor.isActive("heading", { level: 3 });
        case "quote":
          return editor.isActive("blockquote");
        case "ul":
          return editor.isActive("bulletList");
        case "ol":
          return editor.isActive("orderedList");
        case "task":
          return editor.isActive("taskList");
        case "link":
          return editor.isActive("link");
        default:
          return false;
      }
    };

    return (
      <div className={styles.wrap}>
        <div className={styles.page} dir={dir}>
          {header}
          <EditorContent editor={editor} className={styles.surface} />
        </div>
        <div
          className={styles.toolbar}
          role="toolbar"
          aria-label="Formatting"
        >
          <div className={styles.tools}>
            {TOOLS.map((group, gi) => (
              <div key={group.key} className={styles.group}>
                {gi > 0 ? <span className={styles.sep} aria-hidden /> : null}
                {group.items.map((tool) => (
                  <button
                    key={tool.cmd}
                    type="button"
                    className={`${styles.btn} ${active(tool.cmd) ? styles.btnOn : ""}`}
                    title={
                      tool.shortcut
                        ? `${tool.label} (Ctrl+${tool.shortcut.toUpperCase()})`
                        : tool.label
                    }
                    aria-label={tool.label}
                    aria-pressed={active(tool.cmd)}
                    onMouseDown={(e) => e.preventDefault()}
                    onClick={() => run(tool.cmd)}
                  >
                    {tool.icon}
                  </button>
                ))}
              </div>
            ))}
          </div>
          {editor?.isFocused ? (
            <button
              type="button"
              className={styles.done}
              onMouseDown={(e) => e.preventDefault()}
              onClick={() => editor.commands.blur()}
            >
              Done
            </button>
          ) : null}
        </div>
      </div>
    );
  },
);

function TextMark({
  text,
  weight,
  italic,
  strike,
}: {
  text: string;
  weight?: boolean;
  italic?: boolean;
  strike?: boolean;
}) {
  return (
    <span
      className={styles.mark}
      style={{
        fontWeight: weight ? 700 : 600,
        fontStyle: italic ? "italic" : undefined,
        textDecoration: strike ? "line-through" : undefined,
      }}
    >
      {text}
    </span>
  );
}

function CodeIcon() {
  return (
    <svg width="16" height="16" viewBox="0 0 24 24" fill="none" aria-hidden>
      <path
        d="M9 8l-4 4 4 4M15 8l4 4-4 4"
        stroke="currentColor"
        strokeWidth="1.8"
        strokeLinecap="round"
        strokeLinejoin="round"
      />
    </svg>
  );
}

function QuoteIcon() {
  return (
    <svg width="16" height="16" viewBox="0 0 24 24" fill="none" aria-hidden>
      <path
        d="M7 17c2.2 0 3.5-1.6 3.5-3.8V8H6v4.4h2.2c0 1.3-.7 2.2-2.2 2.2V17zm8 0c2.2 0 3.5-1.6 3.5-3.8V8H14v4.4h2.2c0 1.3-.7 2.2-2.2 2.2V17z"
        fill="currentColor"
      />
    </svg>
  );
}

function UlIcon() {
  return (
    <svg width="16" height="16" viewBox="0 0 24 24" fill="none" aria-hidden>
      <circle cx="6" cy="7" r="1.4" fill="currentColor" />
      <circle cx="6" cy="12" r="1.4" fill="currentColor" />
      <circle cx="6" cy="17" r="1.4" fill="currentColor" />
      <path
        d="M10 7h9M10 12h9M10 17h9"
        stroke="currentColor"
        strokeWidth="1.8"
        strokeLinecap="round"
      />
    </svg>
  );
}

function OlIcon() {
  return (
    <svg width="16" height="16" viewBox="0 0 24 24" fill="none" aria-hidden>
      <path
        d="M6 6.5V5h-1.2M4.8 10.8h2.4M6 10.8v4.4M4.8 15.2h2.4M10 6.5h9M10 12h9M10 17.5h9"
        stroke="currentColor"
        strokeWidth="1.7"
        strokeLinecap="round"
        strokeLinejoin="round"
      />
    </svg>
  );
}

function TaskIcon() {
  return (
    <svg width="16" height="16" viewBox="0 0 24 24" fill="none" aria-hidden>
      <rect
        x="4.5"
        y="4.5"
        width="6.5"
        height="6.5"
        rx="1.4"
        stroke="currentColor"
        strokeWidth="1.7"
      />
      <path
        d="M6 7.7l1.4 1.4L11 5.6"
        stroke="currentColor"
        strokeWidth="1.7"
        strokeLinecap="round"
      />
      <path
        d="M13.5 7.5h6.5M4.5 16.5h15"
        stroke="currentColor"
        strokeWidth="1.7"
        strokeLinecap="round"
      />
    </svg>
  );
}

function LinkIcon() {
  return (
    <svg width="16" height="16" viewBox="0 0 24 24" fill="none" aria-hidden>
      <path
        d="M10 13a5 5 0 0 0 7.07 0l1.41-1.41a5 5 0 0 0-7.07-7.07L10 5.93M14 11a5 5 0 0 0-7.07 0L5.52 12.4a5 5 0 0 0 7.07 7.07L14 18.07"
        stroke="currentColor"
        strokeWidth="1.7"
        strokeLinecap="round"
      />
    </svg>
  );
}

function BlockIcon() {
  return (
    <svg width="16" height="16" viewBox="0 0 24 24" fill="none" aria-hidden>
      <rect
        x="4"
        y="5"
        width="16"
        height="14"
        rx="2.2"
        stroke="currentColor"
        strokeWidth="1.7"
      />
      <path
        d="M8 10l-1.6 2L8 14M16 10l1.6 2L16 14M12.6 9.5l-1.2 5"
        stroke="currentColor"
        strokeWidth="1.7"
        strokeLinecap="round"
        strokeLinejoin="round"
      />
    </svg>
  );
}

function TableIcon() {
  return (
    <svg width="16" height="16" viewBox="0 0 24 24" fill="none" aria-hidden>
      <rect
        x="4"
        y="5"
        width="16"
        height="14"
        rx="2"
        stroke="currentColor"
        strokeWidth="1.7"
      />
      <path d="M4 10h16M4 15h16M10 5v14" stroke="currentColor" strokeWidth="1.7" />
    </svg>
  );
}

function HrIcon() {
  return (
    <svg width="16" height="16" viewBox="0 0 24 24" fill="none" aria-hidden>
      <path
        d="M5 12h14"
        stroke="currentColor"
        strokeWidth="1.8"
        strokeLinecap="round"
      />
    </svg>
  );
}
