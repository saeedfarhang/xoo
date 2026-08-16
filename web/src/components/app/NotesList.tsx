"use client";

import { useMemo, useState } from "react";
import type { Note } from "@/lib/api";
import { markdownPreview } from "@/components/MarkdownBody";
import { EmptyState } from "./EmptyState";
import { formatRelative } from "./format";
import { PlusIcon } from "./icons";
import styles from "../AppShell.module.css";

type Props = {
  notes: Note[];
  onCreate: () => void;
  onOpen: (id: string) => void;
};

export function NotesList({ notes, onCreate, onOpen }: Props) {
  const [query, setQuery] = useState("");
  const filtered = useMemo(() => {
    const q = query.trim().toLowerCase();
    if (!q) return notes;
    return notes.filter(
      (n) =>
        n.title.toLowerCase().includes(q) || n.body.toLowerCase().includes(q),
    );
  }, [notes, query]);

  return (
    <section className={styles.section}>
      <div className={styles.toolbar}>
        <h2>
          {notes.length === 0
            ? "Notes"
            : `${notes.length} note${notes.length === 1 ? "" : "s"}`}
        </h2>
      </div>

      {notes.length > 0 ? (
        <label className={styles.noteSearchWrap}>
          <span className={styles.srOnly}>Search notes</span>
          <input
            type="search"
            className={styles.noteSearch}
            value={query}
            onChange={(e) => setQuery(e.target.value)}
            placeholder="Search"
            enterKeyHint="search"
          />
        </label>
      ) : null}

      {notes.length === 0 ? (
        <EmptyState
          title="Nothing here yet"
          body="A quiet place for thoughts. They stay with your Telegram account."
          actionLabel="New note"
          onAction={onCreate}
        />
      ) : filtered.length === 0 ? (
        <p className={styles.noteEmptySearch}>No notes match “{query.trim()}”.</p>
      ) : (
        <ul className={styles.noteList}>
          {filtered.map((n, i) => {
            const preview = markdownPreview(n.body, 140);
            return (
              <li
                key={n.id}
                className={styles.noteListItem}
                style={{ animationDelay: `${Math.min(i, 8) * 24}ms` }}
              >
                <button
                  type="button"
                  className={styles.noteRow}
                  onClick={() => onOpen(n.id)}
                >
                  <div className={styles.noteRowTop}>
                    <p className={styles.listTitle} dir="auto">
                      {n.title || "Untitled"}
                    </p>
                    <time className={styles.listTime} dateTime={n.updated_at}>
                      {formatRelative(n.updated_at)}
                    </time>
                  </div>
                  <p className={styles.notePreviewLine} dir="auto">
                    {preview || "Empty"}
                  </p>
                </button>
              </li>
            );
          })}
        </ul>
      )}

      {notes.length > 0 ? (
        <button
          type="button"
          className={styles.fab}
          onClick={onCreate}
          aria-label="New note"
        >
          <PlusIcon />
          <span className={styles.fabText}>New note</span>
        </button>
      ) : null}
    </section>
  );
}
