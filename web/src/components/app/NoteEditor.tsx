"use client";

import { useCallback, useEffect, useRef, useState } from "react";
import { client, type Note } from "@/lib/api";
import { ActionSheet } from "@/components/ActionSheet";
import { MarkdownBody } from "@/components/MarkdownBody";
import {
  MarkdownEditor,
  type MarkdownEditorHandle,
} from "@/components/MarkdownEditor";
import { hapticNotify, hapticSelect } from "@/lib/telegram";
import { ExportCancelled, saveMarkdown } from "@/lib/saveFile";
import { useKeyboardInset } from "./hooks";
import { BackIcon, ExportIcon, TrashIcon } from "./icons";
import { ListSkeleton } from "./ListSkeleton";
import { nextDirMode, resolveTextDir, type DirMode } from "./textDir";
import styles from "../AppShell.module.css";

export function NoteEditor({
  id,
  workspaceId,
  onCreated,
  onSynced,
  onBack,
  onCancel,
  onDeleted,
  registerBack,
}: {
  id: string | "new";
  workspaceId?: string | null;
  onCreated: (note: Note) => void;
  onSynced: (note: Note) => void;
  onBack: (note: Note | null) => void;
  onCancel: () => void;
  onDeleted: (id: string) => void;
  registerBack: (fn: (() => void) | null) => void;
}) {
  useKeyboardInset();
  const [title, setTitle] = useState("");
  const [body, setBody] = useState("");
  const [mode, setMode] = useState<"write" | "preview">(
    id === "new" ? "write" : "preview",
  );
  const [noteId, setNoteId] = useState<string | null>(id === "new" ? null : id);
  const [saving, setSaving] = useState(false);
  const [loading, setLoading] = useState(id !== "new");
  const [error, setError] = useState<string | null>(null);
  const [dirty, setDirty] = useState(false);
  const [status, setStatus] = useState<"idle" | "saving" | "saved" | "error">(
    "idle",
  );
  const [deleteOpen, setDeleteOpen] = useState(false);
  const [exporting, setExporting] = useState(false);
  const [dirMode, setDirMode] = useState<DirMode>("auto");
  const titleInputRef = useRef<HTMLInputElement>(null);
  const bodyRef = useRef<MarkdownEditorHandle>(null);
  const initial = useRef({ title: "", body: "" });
  const dirtyRef = useRef(false);
  const noteIdRef = useRef(noteId);
  const titleVal = useRef(title);
  const bodyVal = useRef(body);
  const saveTimer = useRef<number | null>(null);
  const persistLock = useRef<Promise<Note | null>>(Promise.resolve(null));
  const latestNote = useRef<Note | null>(null);
  const createdNotified = useRef(false);

  useEffect(() => {
    dirtyRef.current = dirty;
  }, [dirty]);
  useEffect(() => {
    noteIdRef.current = noteId;
  }, [noteId]);
  useEffect(() => {
    titleVal.current = title;
  }, [title]);
  useEffect(() => {
    bodyVal.current = body;
  }, [body]);

  const persist = useCallback(async (): Promise<Note | null> => {
    persistLock.current = persistLock.current.then(async () => {
      const nextTitle = titleVal.current;
      const nextBody = bodyVal.current;
      const empty = !nextTitle.trim() && !nextBody.trim();
      if (empty && !noteIdRef.current) return null;
      if (
        noteIdRef.current &&
        nextTitle === initial.current.title &&
        nextBody === initial.current.body
      ) {
        return latestNote.current;
      }
      setSaving(true);
      setStatus("saving");
      setError(null);
      try {
        let n: Note;
        if (!noteIdRef.current) {
          n = await client.createNote(
            nextTitle || "Untitled",
            nextBody,
            workspaceId,
          );
          setNoteId(n.id);
          noteIdRef.current = n.id;
          if (!createdNotified.current) {
            createdNotified.current = true;
            onCreated(n);
          }
        } else {
          n = await client.updateNote(
            noteIdRef.current,
            nextTitle || "Untitled",
            nextBody,
          );
          onSynced(n);
        }
        latestNote.current = n;
        initial.current = { title: nextTitle, body: nextBody };
        setDirty(false);
        dirtyRef.current = false;
        setStatus("saved");
        return n;
      } catch (e) {
        setStatus("error");
        setError(e instanceof Error ? e.message : "Save failed");
        hapticNotify("error");
        return latestNote.current;
      } finally {
        setSaving(false);
      }
    });
    return persistLock.current;
  }, [onCreated, onSynced, workspaceId]);

  const scheduleSave = useCallback(() => {
    if (saveTimer.current) window.clearTimeout(saveTimer.current);
    saveTimer.current = window.setTimeout(() => {
      void persist();
    }, 650);
  }, [persist]);

  useEffect(() => {
    setDirMode("auto");
  }, [id]);

  useEffect(() => {
    if (id === "new") {
      const t = window.setTimeout(() => titleInputRef.current?.focus(), 60);
      return () => window.clearTimeout(t);
    }
    if (noteIdRef.current === id && !loading) return;
    void (async () => {
      try {
        const n = await client.getNote(id);
        setTitle(n.title);
        setBody(n.body);
        setNoteId(n.id);
        latestNote.current = n;
        initial.current = { title: n.title, body: n.body };
        setMode("preview");
        setStatus("saved");
      } catch (e) {
        setError(e instanceof Error ? e.message : "Failed to load note");
      } finally {
        setLoading(false);
      }
    })();
  }, [id, loading]);

  const leave = useCallback(async () => {
    if (saveTimer.current) window.clearTimeout(saveTimer.current);
    const empty = !titleVal.current.trim() && !bodyVal.current.trim();
    if (!noteIdRef.current && empty) {
      onCancel();
      return;
    }
    const n = await persist();
    onBack(n);
  }, [onBack, onCancel, persist]);

  const handleBack = useCallback(() => {
    void leave();
  }, [leave]);

  useEffect(() => {
    registerBack(handleBack);
    return () => registerBack(null);
  }, [handleBack, registerBack]);

  useEffect(() => {
    const flush = () => {
      if (dirtyRef.current) void persist();
    };
    const onKey = (e: KeyboardEvent) => {
      if ((e.metaKey || e.ctrlKey) && e.key.toLowerCase() === "s") {
        e.preventDefault();
        if (saveTimer.current) window.clearTimeout(saveTimer.current);
        void persist();
      }
    };
    document.addEventListener("visibilitychange", flush);
    window.addEventListener("pagehide", flush);
    window.addEventListener("keydown", onKey);
    return () => {
      document.removeEventListener("visibilitychange", flush);
      window.removeEventListener("pagehide", flush);
      window.removeEventListener("keydown", onKey);
      if (saveTimer.current) window.clearTimeout(saveTimer.current);
    };
  }, [persist]);

  const markDirty = (nextTitle: string, nextBody: string) => {
    const isDirty =
      nextTitle !== initial.current.title || nextBody !== initial.current.body;
    setDirty(isDirty);
    dirtyRef.current = isDirty;
    if (isDirty) scheduleSave();
  };

  const enterWrite = (focus: "title" | "body" = "body") => {
    hapticSelect();
    setMode("write");
    window.setTimeout(() => {
      if (focus === "title") titleInputRef.current?.focus();
      else bodyRef.current?.focus();
    }, 40);
  };

  const exportCurrent = async () => {
    setExporting(true);
    setError(null);
    try {
      await saveMarkdown(titleVal.current, bodyVal.current);
      hapticNotify("success");
    } catch (e) {
      if (e instanceof ExportCancelled) return;
      hapticNotify("error");
      setError(e instanceof Error ? e.message : "Export failed");
    } finally {
      setExporting(false);
    }
  };

  const remove = async () => {
    if (saveTimer.current) window.clearTimeout(saveTimer.current);
    if (!noteId) {
      onCancel();
      return;
    }
    setDeleteOpen(false);
    setSaving(true);
    try {
      await client.deleteNote(noteId);
      hapticNotify("success");
      onDeleted(noteId);
    } catch (e) {
      hapticNotify("error");
      setError(e instanceof Error ? e.message : "Delete failed");
      setSaving(false);
    }
  };

  const textDir = resolveTextDir(dirMode, body.trim() || title);

  const statusLabel =
    exporting
      ? "Exporting…"
      : status === "saving" || saving
        ? "Saving…"
        : status === "saved" && !dirty
          ? "Saved"
          : dirty
            ? "Editing"
            : "";

  const titleField = (
    <input
      ref={titleInputRef}
      id="note-title"
      className={styles.noteTitle}
      value={title}
      onChange={(e) => {
        setTitle(e.target.value);
        markDirty(e.target.value, body);
      }}
      onKeyDown={(e) => {
        if (e.key === "Enter") {
          e.preventDefault();
          bodyRef.current?.focus();
        }
      }}
      placeholder="Title"
      aria-label="Note title"
      enterKeyHint="next"
      autoCapitalize="sentences"
      autoCorrect="on"
      dir={dirMode === "auto" ? "auto" : dirMode}
      readOnly={mode === "preview"}
      onFocus={() => {
        if (mode === "preview") enterWrite("title");
      }}
    />
  );

  const bar = (
    <div className={styles.noteBar}>
      <button
        type="button"
        className={styles.noteBarBack}
        onClick={handleBack}
        aria-label="Back to notes"
      >
        <BackIcon />
        <span>Notes</span>
      </button>
      <span className={styles.noteBarStatus} aria-live="polite">
        {statusLabel}
      </span>
      <div className={styles.noteBarActions}>
        <button
          type="button"
          className={`${styles.noteBarBtn} ${dirMode !== "auto" ? styles.noteBarBtnOn : ""}`}
          aria-label={
            dirMode === "auto"
              ? `Text direction auto, ${textDir}`
              : `Text direction ${dirMode}`
          }
          title={
            dirMode === "auto"
              ? `Auto (${textDir.toUpperCase()})`
              : dirMode.toUpperCase()
          }
          onClick={() => {
            hapticSelect();
            setDirMode(nextDirMode);
          }}
        >
          {textDir === "rtl" ? "RTL" : "LTR"}
        </button>
        <button
          type="button"
          className={`${styles.noteBarBtn} ${mode === "preview" ? styles.noteBarBtnOn : ""}`}
          onClick={() => {
            if (mode === "write") {
              hapticSelect();
              setMode("preview");
            } else {
              enterWrite("body");
            }
          }}
        >
          {mode === "write" ? "Read" : "Edit"}
        </button>
        <button
          type="button"
          className={styles.noteBarIcon}
          disabled={exporting || saving}
          aria-label="Export note as Markdown"
          title="Export Markdown"
          onClick={() => {
            hapticSelect();
            void exportCurrent();
          }}
        >
          <ExportIcon />
        </button>
        <button
          type="button"
          className={styles.noteBarIcon}
          disabled={saving}
          aria-label={noteId ? "Delete note" : "Discard note"}
          onClick={() => {
            if (!noteId) onCancel();
            else setDeleteOpen(true);
          }}
        >
          <TrashIcon />
        </button>
      </div>
    </div>
  );

  if (loading) {
    return (
      <div className={styles.notePad}>
        {bar}
        <ListSkeleton />
      </div>
    );
  }

  return (
    <div className={styles.notePad} data-mode={mode}>
      {bar}
      {error ? (
        <p className={styles.noteError} role="alert">
          {error}
        </p>
      ) : null}

      {mode === "write" ? (
        <MarkdownEditor
          ref={bodyRef}
          header={titleField}
          dir={textDir}
          value={body}
          onChange={(next) => {
            setBody(next);
            markDirty(title, next);
          }}
          placeholder="Start writing"
        />
      ) : (
        <div
          className={styles.noteRead}
          dir={textDir}
          aria-label="Reading note"
          onClick={(e) => {
            if ((e.target as HTMLElement).closest("a")) return;
            enterWrite("body");
          }}
        >
          {titleField}
          <MarkdownBody source={body} />
        </div>
      )}

      <ActionSheet
        open={deleteOpen}
        title="Delete this note?"
        message="This cannot be undone."
        actions={[{ id: "delete", label: "Delete", danger: true }]}
        onClose={() => setDeleteOpen(false)}
        onPick={() => void remove()}
      />
    </div>
  );
}
