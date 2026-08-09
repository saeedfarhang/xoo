"use client";

import {
  useCallback,
  useEffect,
  useId,
  useRef,
  useState,
  type FormEvent,
} from "react";
import {
  client,
  type Checklist,
  type ChecklistInput,
  type ChecklistItem,
  type Note,
  type NotifyOffset,
  type RepeatRule,
} from "@/lib/api";

const NOTIFY_OPTIONS: { key: NotifyOffset; label: string }[] = [
  { key: "at_due", label: "At due" },
  { key: "15m", label: "15 min" },
  { key: "1h", label: "1 hour" },
  { key: "1d", label: "1 day" },
];

function browserTZ(): string {
  try {
    return Intl.DateTimeFormat().resolvedOptions().timeZone || "UTC";
  } catch {
    return "UTC";
  }
}
import {
  applyTelegramChrome,
  getWebApp,
  hapticImpact,
  hapticNotify,
  hapticSelect,
} from "@/lib/telegram";
import { useTheme } from "@/lib/theme";
import styles from "./AppShell.module.css";

type Tab = "notes" | "checklists";
type View =
  | { kind: "list" }
  | { kind: "note"; id: string | "new" }
  | { kind: "checklist"; id: string | "new" };

function formatRelative(iso: string): string {
  const date = new Date(iso);
  const diff = Date.now() - date.getTime();
  const sec = Math.round(diff / 1000);
  if (sec < 45) return "Just now";
  const min = Math.round(sec / 60);
  if (min < 60) return `${min}m ago`;
  const hr = Math.round(min / 60);
  if (hr < 24) return `${hr}h ago`;
  const day = Math.round(hr / 24);
  if (day < 7) return `${day}d ago`;
  return date.toLocaleDateString(undefined, {
    month: "short",
    day: "numeric",
  });
}

function previewText(text: string, max = 72): string {
  const cleaned = text.replace(/\s+/g, " ").trim();
  if (!cleaned) return "";
  return cleaned.length > max ? `${cleaned.slice(0, max - 1)}…` : cleaned;
}

const WEEKDAY_LABELS = ["Sun", "Mon", "Tue", "Wed", "Thu", "Fri", "Sat"] as const;

function formatDueChip(dueDate?: string | null, dueTime?: string | null): string {
  const parts: string[] = [];
  if (dueDate) {
    const d = new Date(`${dueDate}T12:00:00`);
    if (!Number.isNaN(d.getTime())) {
      parts.push(
        d.toLocaleDateString(undefined, { weekday: "short", month: "short", day: "numeric" }),
      );
    } else {
      parts.push(dueDate);
    }
  }
  if (dueTime) parts.push(dueTime.slice(0, 5));
  return parts.join(" · ");
}

function formatRepeatBadge(c: Checklist): string | null {
  const rule = c.repeat_rule || "none";
  if (rule === "none") return null;
  if (rule === "daily") return "Daily";
  if (rule === "weekly") {
    const days = c.repeat_weekdays?.length
      ? c.repeat_weekdays
      : c.occurrence_date
        ? [new Date(`${c.occurrence_date}T12:00:00`).getDay()]
        : [];
    if (days.length === 1) return `Weekly · ${WEEKDAY_LABELS[days[0]]}`;
    return "Weekly";
  }
  if (rule === "weekdays") {
    const days = [...(c.repeat_weekdays || [])].sort((a, b) => a - b);
    if (days.length === 0) return "Custom";
    return days.map((d) => WEEKDAY_LABELS[d]).join("·");
  }
  return null;
}

function useTelegramBack(active: boolean, onBack: () => void) {
  useEffect(() => {
    const back = getWebApp()?.BackButton;
    if (!back) return;
    if (!active) {
      back.hide();
      return;
    }
    const handler = () => onBack();
    back.show();
    back.onClick(handler);
    return () => {
      back.offClick(handler);
      back.hide();
    };
  }, [active, onBack]);
}

export function AppShell() {
  const { theme, toggle } = useTheme();
  const [tab, setTab] = useState<Tab>("notes");
  const [view, setView] = useState<View>({ kind: "list" });
  const [notes, setNotes] = useState<Note[]>([]);
  const [checklists, setChecklists] = useState<Checklist[]>([]);
  const [loading, setLoading] = useState(true);
  const [error, setError] = useState<string | null>(null);
  const [userLabel, setUserLabel] = useState("");

  const refresh = useCallback(async () => {
    setError(null);
    try {
      const [me, n, c] = await Promise.all([
        client.me(),
        client.listNotes(),
        client.listChecklists(),
      ]);
      setUserLabel(me.first_name || me.username || `User ${me.id}`);
      setNotes(n);
      setChecklists(c);
    } catch (e) {
      setError(e instanceof Error ? e.message : "Failed to load");
    } finally {
      setLoading(false);
    }
  }, []);

  useEffect(() => {
    void refresh();
  }, [refresh]);

  useEffect(() => {
    applyTelegramChrome(theme);
  }, [theme]);

  const goList = useCallback(() => {
    setView({ kind: "list" });
  }, []);

  const leaveEditor = useCallback(async () => {
    await refresh();
    setView({ kind: "list" });
  }, [refresh]);

  const editorBackRef = useRef<(() => void) | null>(null);

  const requestEditorBack = useCallback(() => {
    if (editorBackRef.current) {
      editorBackRef.current();
      return;
    }
    void leaveEditor();
  }, [leaveEditor]);

  useTelegramBack(view.kind !== "list", requestEditorBack);

  const openTab = (t: Tab) => {
    if (t === tab && view.kind === "list") return;
    hapticSelect();
    setTab(t);
    setView({ kind: "list" });
  };

  const inEditor = view.kind !== "list";

  return (
    <div className={styles.shell} data-view={view.kind}>
      <header className={styles.header}>
        {inEditor ? (
          <button
            type="button"
            className={styles.backBtn}
            onClick={requestEditorBack}
            aria-label="Back to list"
          >
            <BackIcon />
            <span>Back</span>
          </button>
        ) : (
          <div className={styles.brand}>
            <span className={styles.brandMark} aria-hidden />
            <div className={styles.brandText}>
              <span className={styles.brandName}>Xoo</span>
              {userLabel ? (
                <span className={styles.brandSub}>{userLabel}</span>
              ) : null}
            </div>
          </div>
        )}
        <button
          type="button"
          className={styles.themeBtn}
          onClick={() => {
            hapticImpact("soft");
            toggle();
          }}
          aria-label={theme === "dark" ? "Switch to light mode" : "Switch to dark mode"}
          title={theme === "dark" ? "Light mode" : "Dark mode"}
        >
          {theme === "dark" ? <SunIcon /> : <MoonIcon />}
        </button>
      </header>

      {!inEditor ? (
        <div className={styles.tabs} role="tablist" aria-label="Sections">
          <div
            className={styles.tabThumb}
            data-active={tab}
            aria-hidden
          />
          <button
            type="button"
            role="tab"
            aria-selected={tab === "notes"}
            className={`${styles.tab} ${tab === "notes" ? styles.tabActive : ""}`}
            onClick={() => openTab("notes")}
          >
            Notes
          </button>
          <button
            type="button"
            role="tab"
            aria-selected={tab === "checklists"}
            className={`${styles.tab} ${tab === "checklists" ? styles.tabActive : ""}`}
            onClick={() => openTab("checklists")}
          >
            Checklists
          </button>
        </div>
      ) : null}

      <main className={styles.main}>
        {error && !inEditor ? (
          <div className={styles.errorBanner} role="alert">
            <p>{error}</p>
            <button
              type="button"
              className={styles.ghostBtn}
              onClick={() => {
                setLoading(true);
                void refresh();
              }}
            >
              Retry
            </button>
          </div>
        ) : null}

        {loading ? <ListSkeleton /> : null}

        {!loading && view.kind === "list" && tab === "notes" ? (
          <NotesList
            notes={notes}
            onCreate={() => {
              hapticImpact("light");
              setView({ kind: "note", id: "new" });
            }}
            onOpen={(id) => {
              hapticImpact("light");
              setView({ kind: "note", id });
            }}
          />
        ) : null}

        {!loading && view.kind === "list" && tab === "checklists" ? (
          <ChecklistsList
            checklists={checklists}
            onCreate={() => {
              hapticImpact("light");
              setView({ kind: "checklist", id: "new" });
            }}
            onOpen={(id) => {
              hapticImpact("light");
              setView({ kind: "checklist", id });
            }}
            onRefresh={refresh}
          />
        ) : null}

        {!loading && view.kind === "note" ? (
          <NoteEditor
            id={view.id}
            onBack={leaveEditor}
            onCancel={goList}
            registerBack={(fn) => {
              editorBackRef.current = fn;
            }}
          />
        ) : null}

        {!loading && view.kind === "checklist" ? (
          <ChecklistEditor
            id={view.id}
            onBack={leaveEditor}
            onCancel={goList}
            registerBack={(fn) => {
              editorBackRef.current = fn;
            }}
          />
        ) : null}
      </main>
    </div>
  );
}

function NotesList({
  notes,
  onCreate,
  onOpen,
}: {
  notes: Note[];
  onCreate: () => void;
  onOpen: (id: string) => void;
}) {
  return (
    <section className={styles.section}>
      <div className={styles.toolbar}>
        <h2>
          {notes.length === 0
            ? "Notes"
            : `${notes.length} note${notes.length === 1 ? "" : "s"}`}
        </h2>
      </div>

      {notes.length === 0 ? (
        <EmptyState
          title="No notes yet"
          body="Capture a thought — it stays with your Telegram account."
          actionLabel="New note"
          onAction={onCreate}
        />
      ) : (
        <ul className={styles.list}>
          {notes.map((n, i) => {
            const preview = previewText(n.body);
            return (
              <li
                key={n.id}
                className={styles.listItemWrap}
                style={{ animationDelay: `${Math.min(i, 8) * 30}ms` }}
              >
                <button
                  type="button"
                  className={styles.listItem}
                  onClick={() => onOpen(n.id)}
                >
                  <div className={styles.listItemTop}>
                    <p className={styles.listTitle}>{n.title || "Untitled"}</p>
                    <time className={styles.listTime} dateTime={n.updated_at}>
                      {formatRelative(n.updated_at)}
                    </time>
                  </div>
                  <p className={styles.listMeta}>
                    {preview || "Empty note"}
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
          <span>New note</span>
        </button>
      ) : null}
    </section>
  );
}

function ChecklistsList({
  checklists,
  onCreate,
  onOpen,
  onRefresh,
}: {
  checklists: Checklist[];
  onCreate: () => void;
  onOpen: (id: string) => void;
  onRefresh: () => Promise<void>;
}) {
  const [selecting, setSelecting] = useState(false);
  const [selected, setSelected] = useState<Set<string>>(new Set());
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState<string | null>(null);

  const exitSelect = () => {
    setSelecting(false);
    setSelected(new Set());
    setError(null);
  };

  const toggleSelected = (id: string) => {
    setSelected((prev) => {
      const next = new Set(prev);
      if (next.has(id)) next.delete(id);
      else next.add(id);
      return next;
    });
    hapticSelect();
  };

  const allSelected =
    checklists.length > 0 && selected.size === checklists.length;

  const toggleSelectAll = () => {
    if (allSelected) {
      setSelected(new Set());
    } else {
      setSelected(new Set(checklists.map((c) => c.id)));
    }
    hapticSelect();
  };

  const deleteSelected = async () => {
    const ids = [...selected];
    if (ids.length === 0) return;
    if (
      !confirm(
        `Delete ${ids.length} checklist${ids.length === 1 ? "" : "s"}? This cannot be undone.`,
      )
    ) {
      return;
    }
    setBusy(true);
    setError(null);
    try {
      await client.deleteChecklists(ids);
      hapticNotify("success");
      exitSelect();
      await onRefresh();
    } catch (e) {
      hapticNotify("error");
      setError(e instanceof Error ? e.message : "Delete failed");
    } finally {
      setBusy(false);
    }
  };

  return (
    <section className={styles.section}>
      <div className={styles.toolbar}>
        <h2>
          {selecting
            ? `${selected.size} selected`
            : checklists.length === 0
              ? "Checklists"
              : `${checklists.length} list${checklists.length === 1 ? "" : "s"}`}
        </h2>
        {checklists.length > 0 ? (
          <div className={styles.toolbarActions}>
            {selecting ? (
              <>
                <button
                  type="button"
                  className={styles.ghostBtn}
                  onClick={toggleSelectAll}
                  disabled={busy}
                >
                  {allSelected ? "Clear" : "All"}
                </button>
                <button
                  type="button"
                  className={styles.ghostBtn}
                  onClick={exitSelect}
                  disabled={busy}
                >
                  Cancel
                </button>
              </>
            ) : (
              <button
                type="button"
                className={styles.ghostBtn}
                onClick={() => {
                  setSelecting(true);
                  hapticImpact("light");
                }}
              >
                Select
              </button>
            )}
          </div>
        ) : null}
      </div>

      {error ? (
        <p className={styles.error} role="alert">
          {error}
        </p>
      ) : null}

      {checklists.length === 0 ? (
        <EmptyState
          title="No checklists yet"
          body="Track tasks with quick toggles — perfect for shopping and habits."
          actionLabel="New list"
          onAction={onCreate}
        />
      ) : (
        <ul className={styles.list}>
          {checklists.map((c, i) => {
            const items = c.items || [];
            const done = items.filter((item) => item.done).length;
            const total = items.length;
            const pct = total === 0 ? 0 : Math.round((done / total) * 100);
            const isOn = selected.has(c.id);
            return (
              <li
                key={c.id}
                className={styles.listItemWrap}
                style={{ animationDelay: `${Math.min(i, 8) * 30}ms` }}
              >
                <div
                  className={`${styles.listRow} ${isOn ? styles.listRowSelected : ""}`}
                >
                  {selecting ? (
                    <button
                      type="button"
                      className={`${styles.selectBox} ${isOn ? styles.selectBoxOn : ""}`}
                      onClick={() => toggleSelected(c.id)}
                      aria-label={isOn ? "Deselect" : "Select"}
                      aria-pressed={isOn}
                      disabled={busy}
                    >
                      {isOn ? <CheckIcon /> : null}
                    </button>
                  ) : null}
                  <button
                    type="button"
                    className={styles.listItem}
                    onClick={() => {
                      if (selecting) toggleSelected(c.id);
                      else onOpen(c.id);
                    }}
                    disabled={busy}
                  >
                    <div className={styles.listItemTop}>
                      <p className={styles.listTitle}>{c.title}</p>
                      <time
                        className={styles.listTime}
                        dateTime={c.occurrence_date || c.updated_at}
                      >
                        {c.occurrence_date
                          ? formatDueChip(c.occurrence_date, c.due_time)
                          : formatRelative(c.updated_at)}
                      </time>
                    </div>
                    {(formatRepeatBadge(c) ||
                      formatDueChip(c.due_date, c.due_time) ||
                      c.notify_enabled) && (
                      <div className={styles.badgeRow}>
                        {formatRepeatBadge(c) ? (
                          <span className={styles.badge}>
                            {formatRepeatBadge(c)}
                          </span>
                        ) : null}
                        {c.notify_enabled ? (
                          <span className={styles.badge}>Notify</span>
                        ) : null}
                        {!c.occurrence_date &&
                        formatDueChip(c.due_date, c.due_time) ? (
                          <span className={styles.badgeMuted}>
                            {formatDueChip(c.due_date, c.due_time)}
                          </span>
                        ) : null}
                      </div>
                    )}
                    <div className={styles.progressRow}>
                      <div
                        className={styles.progressTrack}
                        role="progressbar"
                        aria-valuenow={pct}
                        aria-valuemin={0}
                        aria-valuemax={100}
                        aria-label={`${done} of ${total} done`}
                      >
                        <span
                          className={styles.progressFill}
                          style={{ width: `${pct}%` }}
                        />
                      </div>
                      <span className={styles.listMeta}>
                        {total === 0 ? "No items" : `${done}/${total}`}
                      </span>
                    </div>
                  </button>
                </div>
              </li>
            );
          })}
        </ul>
      )}

      {selecting && selected.size > 0 ? (
        <button
          type="button"
          className={styles.fabDanger}
          onClick={() => void deleteSelected()}
          disabled={busy}
          aria-label="Delete selected"
        >
          <CloseIcon />
          <span>{busy ? "Deleting…" : `Delete ${selected.size}`}</span>
        </button>
      ) : checklists.length > 0 && !selecting ? (
        <button
          type="button"
          className={styles.fab}
          onClick={onCreate}
          aria-label="New checklist"
        >
          <PlusIcon />
          <span>New list</span>
        </button>
      ) : null}
    </section>
  );
}

function EmptyState({
  title,
  body,
  actionLabel,
  onAction,
}: {
  title: string;
  body: string;
  actionLabel: string;
  onAction: () => void;
}) {
  return (
    <div className={styles.empty}>
      <div className={styles.emptyMark} aria-hidden />
      <strong>{title}</strong>
      <p>{body}</p>
      <button type="button" className={styles.primaryBtn} onClick={onAction}>
        {actionLabel}
      </button>
    </div>
  );
}

function ListSkeleton() {
  return (
    <div className={styles.skeleton} aria-busy="true" aria-label="Loading">
      <div className={styles.skelLine} />
      <div className={styles.skelCard} />
      <div className={styles.skelCard} />
      <div className={styles.skelCard} />
    </div>
  );
}

function NoteEditor({
  id,
  onBack,
  onCancel,
  registerBack,
}: {
  id: string | "new";
  onBack: () => Promise<void>;
  onCancel: () => void;
  registerBack: (fn: (() => void) | null) => void;
}) {
  const [title, setTitle] = useState("");
  const [body, setBody] = useState("");
  const [noteId, setNoteId] = useState<string | null>(id === "new" ? null : id);
  const [saving, setSaving] = useState(false);
  const [loading, setLoading] = useState(id !== "new");
  const [error, setError] = useState<string | null>(null);
  const [dirty, setDirty] = useState(false);
  const titleRef = useRef<HTMLInputElement>(null);
  const initial = useRef({ title: "", body: "" });
  const dirtyRef = useRef(false);
  const noteIdRef = useRef(noteId);

  useEffect(() => {
    dirtyRef.current = dirty;
  }, [dirty]);

  useEffect(() => {
    noteIdRef.current = noteId;
  }, [noteId]);

  useEffect(() => {
    if (id === "new") {
      const t = window.setTimeout(() => titleRef.current?.focus(), 80);
      return () => window.clearTimeout(t);
    }
    void (async () => {
      try {
        const n = await client.getNote(id);
        setTitle(n.title);
        setBody(n.body);
        setNoteId(n.id);
        initial.current = { title: n.title, body: n.body };
      } catch (e) {
        setError(e instanceof Error ? e.message : "Failed to load note");
      } finally {
        setLoading(false);
      }
    })();
  }, [id]);

  const handleBack = useCallback(() => {
    if (dirtyRef.current) {
      if (!confirm("Discard unsaved changes?")) return;
    }
    if (!noteIdRef.current) {
      onCancel();
      return;
    }
    void onBack();
  }, [onBack, onCancel]);

  useEffect(() => {
    registerBack(handleBack);
    return () => registerBack(null);
  }, [handleBack, registerBack]);

  const markDirty = (nextTitle: string, nextBody: string) => {
    setDirty(
      nextTitle !== initial.current.title || nextBody !== initial.current.body,
    );
  };

  const save = async () => {
    setSaving(true);
    setError(null);
    try {
      if (!noteId) {
        const n = await client.createNote(title || "Untitled", body);
        setNoteId(n.id);
      } else {
        await client.updateNote(noteId, title || "Untitled", body);
      }
      hapticNotify("success");
      await onBack();
    } catch (e) {
      hapticNotify("error");
      setError(e instanceof Error ? e.message : "Save failed");
      setSaving(false);
    }
  };

  const remove = async () => {
    if (!noteId) {
      onCancel();
      return;
    }
    if (!confirm("Delete this note?")) return;
    setSaving(true);
    try {
      await client.deleteNote(noteId);
      hapticNotify("success");
      await onBack();
    } catch (e) {
      hapticNotify("error");
      setError(e instanceof Error ? e.message : "Delete failed");
      setSaving(false);
    }
  };

  if (loading) {
    return <ListSkeleton />;
  }

  return (
    <div className={styles.editor}>
      {error ? (
        <p className={styles.error} role="alert">
          {error}
        </p>
      ) : null}

      <div className={styles.field}>
        <input
          ref={titleRef}
          id="note-title"
          className={styles.titleInput}
          value={title}
          onChange={(e) => {
            setTitle(e.target.value);
            markDirty(e.target.value, body);
          }}
          placeholder="Untitled"
          aria-label="Note title"
        />
      </div>
      <div className={`${styles.field} ${styles.fieldGrow}`}>
        <textarea
          id="note-body"
          className={styles.bodyArea}
          value={body}
          onChange={(e) => {
            setBody(e.target.value);
            markDirty(title, e.target.value);
          }}
          placeholder="Write something…"
          aria-label="Note body"
        />
      </div>

      <div className={styles.editorBar}>
        <button
          type="button"
          className={styles.dangerGhost}
          disabled={saving}
          onClick={() => void remove()}
        >
          {noteId ? "Delete" : "Discard"}
        </button>
        <div className={styles.editorBarRight}>
          {dirty || !noteId ? (
            <span className={styles.saveHint}>Unsaved</span>
          ) : (
            <span className={styles.saveHintMuted}>Saved</span>
          )}
          <button
            type="button"
            className={styles.primaryBtn}
            disabled={saving || (!dirty && !!noteId)}
            onClick={() => void save()}
          >
            {saving ? "Saving…" : "Save"}
          </button>
        </div>
      </div>
    </div>
  );
}

function ChecklistEditor({
  id,
  onBack,
  onCancel,
  registerBack,
}: {
  id: string | "new";
  onBack: () => Promise<void>;
  onCancel: () => void;
  registerBack: (fn: (() => void) | null) => void;
}) {
  const [title, setTitle] = useState("");
  const [list, setList] = useState<Checklist | null>(null);
  const [items, setItems] = useState<ChecklistItem[]>([]);
  const [dueDate, setDueDate] = useState("");
  const [dueTime, setDueTime] = useState("");
  const [repeatRule, setRepeatRule] = useState<RepeatRule>("none");
  const [weekdays, setWeekdays] = useState<number[]>([]);
  const [notifyEnabled, setNotifyEnabled] = useState(false);
  const [notifyOffsets, setNotifyOffsets] = useState<NotifyOffset[]>([
    "at_due",
  ]);
  const [newItem, setNewItem] = useState("");
  const [newItemDate, setNewItemDate] = useState("");
  const [newItemTime, setNewItemTime] = useState("");
  const [scheduleItemId, setScheduleItemId] = useState<string | null>(null);
  const [saving, setSaving] = useState(false);
  const [loading, setLoading] = useState(id !== "new");
  const [error, setError] = useState<string | null>(null);
  const [metaDirty, setMetaDirty] = useState(false);
  const titleRef = useRef<HTMLInputElement>(null);
  const addRef = useRef<HTMLInputElement>(null);
  const formId = useId();
  const listRef = useRef<Checklist | null>(null);

  useEffect(() => {
    listRef.current = list;
  }, [list]);

  const applyList = (c: Checklist) => {
    setList(c);
    setTitle(c.title);
    setItems(c.items || []);
    setDueDate(c.due_date || "");
    setDueTime(c.due_time || "");
    setRepeatRule(c.repeat_rule || "none");
    setWeekdays(c.repeat_weekdays || []);
    setNotifyEnabled(!!c.notify_enabled);
    setNotifyOffsets(
      c.notify_offsets?.length
        ? (c.notify_offsets as NotifyOffset[])
        : ["at_due"],
    );
    setMetaDirty(false);
  };

  const buildMetaInput = useCallback((): ChecklistInput => {
    const offsets =
      notifyEnabled && notifyOffsets.length === 0
        ? (["at_due"] as NotifyOffset[])
        : notifyOffsets;
    return {
      title: title.trim() || "Checklist",
      due_date: dueDate || undefined,
      due_time: dueTime || undefined,
      clear_due_date: !dueDate,
      clear_due_time: !dueTime,
      repeat_rule: repeatRule,
      repeat_weekdays: weekdays,
      notify_enabled: notifyEnabled,
      notify_offsets: notifyEnabled ? offsets : [],
      notify_tz: browserTZ(),
    };
  }, [
    title,
    dueDate,
    dueTime,
    repeatRule,
    weekdays,
    notifyEnabled,
    notifyOffsets,
  ]);

  const ensureList = useCallback(async (): Promise<Checklist> => {
    if (list) return list;
    const c = await client.createChecklist(buildMetaInput());
    applyList(c);
    return c;
  }, [list, buildMetaInput]);

  useEffect(() => {
    if (id === "new") {
      const t = window.setTimeout(() => titleRef.current?.focus(), 80);
      return () => window.clearTimeout(t);
    }
    void (async () => {
      try {
        const c = await client.getChecklist(id);
        applyList(c);
      } catch (e) {
        setError(e instanceof Error ? e.message : "Failed to load");
      } finally {
        setLoading(false);
      }
    })();
  }, [id]);

  const handleBack = useCallback(() => {
    if (!listRef.current) {
      onCancel();
      return;
    }
    void onBack();
  }, [onBack, onCancel]);

  useEffect(() => {
    registerBack(handleBack);
    return () => registerBack(null);
  }, [handleBack, registerBack]);

  const saveMeta = async () => {
    setSaving(true);
    setError(null);
    try {
      const current = await ensureList();
      const c = await client.updateChecklist(current.id, buildMetaInput());
      applyList(c);
      hapticNotify("success");
    } catch (e) {
      hapticNotify("error");
      setError(e instanceof Error ? e.message : "Save failed");
    } finally {
      setSaving(false);
    }
  };

  const addItem = async (e?: FormEvent) => {
    e?.preventDefault();
    const text = newItem.trim();
    if (!text) return;
    setSaving(true);
    setError(null);
    try {
      const current = await ensureList();
      const item = await client.addItem(current.id, {
        text,
        due_date: newItemDate || undefined,
        due_time: newItemTime || undefined,
        clear_due_date: !newItemDate,
        clear_due_time: !newItemTime,
      });
      const refreshed = await client.getChecklist(current.id);
      applyList(refreshed);
      setItems((prev) => {
        if (prev.some((i) => i.id === item.id)) return prev;
        return [...prev, item];
      });
      setNewItem("");
      setNewItemDate("");
      setNewItemTime("");
      hapticImpact("light");
      window.setTimeout(() => addRef.current?.focus(), 0);
    } catch (err) {
      hapticNotify("error");
      setError(err instanceof Error ? err.message : "Add failed");
    } finally {
      setSaving(false);
    }
  };

  const toggleItem = async (item: ChecklistItem) => {
    if (!list) return;
    const next = !item.done;
    setItems((prev) =>
      prev.map((i) => (i.id === item.id ? { ...i, done: next } : i)),
    );
    hapticSelect();
    try {
      await client.updateItem(list.id, item.id, { done: next });
    } catch (e) {
      setItems((prev) =>
        prev.map((i) => (i.id === item.id ? { ...i, done: item.done } : i)),
      );
      setError(e instanceof Error ? e.message : "Update failed");
    }
  };

  const editItem = async (item: ChecklistItem, text: string) => {
    if (!list || text === item.text) return;
    setItems((prev) =>
      prev.map((i) => (i.id === item.id ? { ...i, text } : i)),
    );
    try {
      await client.updateItem(list.id, item.id, { text });
    } catch (e) {
      setItems((prev) =>
        prev.map((i) => (i.id === item.id ? { ...i, text: item.text } : i)),
      );
      setError(e instanceof Error ? e.message : "Update failed");
    }
  };

  const updateItemSchedule = async (
    item: ChecklistItem,
    nextDate: string,
    nextTime: string,
  ) => {
    if (!list) return;
    setItems((prev) =>
      prev.map((i) =>
        i.id === item.id
          ? {
              ...i,
              due_date: nextDate || null,
              due_time: nextTime || null,
            }
          : i,
      ),
    );
    try {
      const updated = await client.updateItem(list.id, item.id, {
        due_date: nextDate || undefined,
        due_time: nextTime || undefined,
        clear_due_date: !nextDate,
        clear_due_time: !nextTime,
      });
      setItems((prev) => prev.map((i) => (i.id === item.id ? updated : i)));
    } catch (e) {
      setError(e instanceof Error ? e.message : "Update failed");
    }
  };

  const removeItem = async (itemId: string) => {
    if (!list) return;
    const prev = items;
    setItems((p) => p.filter((i) => i.id !== itemId));
    hapticImpact("soft");
    try {
      await client.deleteItem(list.id, itemId);
    } catch (e) {
      setItems(prev);
      setError(e instanceof Error ? e.message : "Delete failed");
    }
  };

  const removeList = async () => {
    if (!list) {
      onCancel();
      return;
    }
    if (!confirm("Delete this checklist occurrence?")) return;
    setSaving(true);
    try {
      await client.deleteChecklist(list.id);
      hapticNotify("success");
      await onBack();
    } catch (e) {
      hapticNotify("error");
      setError(e instanceof Error ? e.message : "Delete failed");
      setSaving(false);
    }
  };

  const toggleWeekday = (day: number) => {
    setMetaDirty(true);
    setWeekdays((prev) => {
      if (prev.includes(day)) return prev.filter((d) => d !== day);
      return [...prev, day].sort((a, b) => a - b);
    });
  };

  const setRule = (rule: RepeatRule) => {
    setMetaDirty(true);
    setRepeatRule(rule);
    if (rule === "weekly" && weekdays.length === 0) {
      const base = dueDate || new Date().toISOString().slice(0, 10);
      setWeekdays([new Date(`${base}T12:00:00`).getDay()]);
    }
    if (rule === "weekdays" && weekdays.length === 0) {
      setWeekdays([1, 2, 3, 4, 5]);
    }
  };

  const done = items.filter((i) => i.done).length;
  const total = items.length;
  const pct = total === 0 ? 0 : Math.round((done / total) * 100);
  const repeating = repeatRule !== "none";

  if (loading) {
    return <ListSkeleton />;
  }

  return (
    <div className={styles.editor}>
      {error ? (
        <p className={styles.error} role="alert">
          {error}
        </p>
      ) : null}

      <div className={styles.field}>
        <input
          ref={titleRef}
          id="list-title"
          className={styles.titleInput}
          value={title}
          onChange={(e) => {
            setTitle(e.target.value);
            setMetaDirty(true);
          }}
          onBlur={() => {
            if (metaDirty && (list || title.trim())) {
              void saveMeta();
            }
          }}
          placeholder="Checklist title"
          aria-label="Checklist title"
        />
      </div>

      <div className={styles.scheduleCard}>
        <div className={styles.scheduleRow}>
          <label className={styles.scheduleField}>
            <span>Date</span>
            <input
              type="date"
              className={styles.scheduleInput}
              value={dueDate}
              onChange={(e) => {
                setDueDate(e.target.value);
                setMetaDirty(true);
              }}
            />
          </label>
          <label className={styles.scheduleField}>
            <span>Time</span>
            <input
              type="time"
              className={styles.scheduleInput}
              value={dueTime}
              onChange={(e) => {
                setDueTime(e.target.value);
                setMetaDirty(true);
              }}
            />
          </label>
          {(dueDate || dueTime) && (
            <button
              type="button"
              className={styles.clearChip}
              onClick={() => {
                setDueDate("");
                setDueTime("");
                setMetaDirty(true);
              }}
            >
              Clear
            </button>
          )}
        </div>

        <div className={styles.repeatSeg} role="group" aria-label="Repeat">
          {(
            [
              ["none", "Off"],
              ["daily", "Daily"],
              ["weekly", "Weekly"],
              ["weekdays", "Custom"],
            ] as const
          ).map(([value, label]) => (
            <button
              key={value}
              type="button"
              className={`${styles.repeatBtn} ${repeatRule === value ? styles.repeatBtnOn : ""}`}
              onClick={() => setRule(value)}
            >
              {label}
            </button>
          ))}
        </div>

        {(repeatRule === "weekly" || repeatRule === "weekdays") && (
          <div className={styles.weekdayRow} role="group" aria-label="Weekdays">
            {WEEKDAY_LABELS.map((label, day) => (
              <button
                key={label}
                type="button"
                className={`${styles.weekdayBtn} ${weekdays.includes(day) ? styles.weekdayBtnOn : ""}`}
                onClick={() => toggleWeekday(day)}
                aria-pressed={weekdays.includes(day)}
              >
                {label[0]}
              </button>
            ))}
          </div>
        )}

        {repeating ? (
          <p className={styles.scheduleHint}>
            Future copies update when you change this list&apos;s structure.
            Checked state stays per day.
          </p>
        ) : null}

        <div className={styles.notifyBlock}>
          <label className={styles.notifyToggle}>
            <input
              type="checkbox"
              checked={notifyEnabled}
              onChange={(e) => {
                setNotifyEnabled(e.target.checked);
                setMetaDirty(true);
                if (e.target.checked && notifyOffsets.length === 0) {
                  setNotifyOffsets(["at_due"]);
                }
              }}
            />
            <span>Notify me on Telegram</span>
          </label>
          {notifyEnabled ? (
            <>
              <div
                className={styles.notifyOffsets}
                role="group"
                aria-label="Reminder times"
              >
                {NOTIFY_OPTIONS.map(({ key, label }) => {
                  const on = notifyOffsets.includes(key);
                  return (
                    <button
                      key={key}
                      type="button"
                      className={`${styles.notifyChip} ${on ? styles.notifyChipOn : ""}`}
                      aria-pressed={on}
                      onClick={() => {
                        setMetaDirty(true);
                        setNotifyOffsets((prev) => {
                          if (prev.includes(key)) {
                            const next = prev.filter((o) => o !== key);
                            return next.length ? next : prev;
                          }
                          return [...prev, key];
                        });
                      }}
                    >
                      {label}
                    </button>
                  );
                })}
              </div>
              <p className={styles.scheduleHint}>
                Uses this list&apos;s and items&apos; due dates. Done items are
                skipped. Date-only dues notify at 09:00.
              </p>
            </>
          ) : null}
        </div>

        {metaDirty ? (
          <button
            type="button"
            className={styles.primaryBtn}
            disabled={saving}
            onClick={() => void saveMeta()}
          >
            {saving ? "Saving…" : "Save schedule"}
          </button>
        ) : null}
      </div>

      {total > 0 ? (
        <div className={styles.checkSummary}>
          <div
            className={styles.progressTrack}
            role="progressbar"
            aria-valuenow={pct}
            aria-valuemin={0}
            aria-valuemax={100}
          >
            <span
              className={styles.progressFill}
              style={{ width: `${pct}%` }}
            />
          </div>
          <span>
            {done}/{total} done
          </span>
        </div>
      ) : null}

      <ul className={styles.checkList}>
        {items.map((item) => {
          const chip = formatDueChip(item.due_date, item.due_time);
          const open = scheduleItemId === item.id;
          return (
            <li key={item.id} className={styles.checkRowWrap}>
              <div className={styles.checkRow}>
                <button
                  type="button"
                  className={`${styles.checkBox} ${item.done ? styles.checkBoxOn : ""}`}
                  onClick={() => void toggleItem(item)}
                  aria-label={item.done ? "Mark incomplete" : "Mark complete"}
                  aria-pressed={item.done}
                >
                  {item.done ? <CheckIcon /> : null}
                </button>
                <div className={styles.checkBody}>
                  <input
                    className={`${styles.checkText} ${item.done ? styles.checkTextDone : ""}`}
                    defaultValue={item.text}
                    onBlur={(e) => {
                      void editItem(item, e.target.value.trim() || item.text);
                    }}
                    onKeyDown={(e) => {
                      if (e.key === "Enter") {
                        (e.target as HTMLInputElement).blur();
                      }
                    }}
                    aria-label="Item text"
                  />
                  {chip ? <span className={styles.itemChip}>{chip}</span> : null}
                </div>
                <button
                  type="button"
                  className={styles.scheduleToggle}
                  onClick={() =>
                    setScheduleItemId((cur) => (cur === item.id ? null : item.id))
                  }
                  aria-label="Item schedule"
                  aria-expanded={open}
                >
                  <ClockIcon />
                </button>
                <button
                  type="button"
                  className={styles.checkDelete}
                  onClick={() => void removeItem(item.id)}
                  aria-label="Delete item"
                >
                  <CloseIcon />
                </button>
              </div>
              {open ? (
                <div className={styles.itemSchedule}>
                  <input
                    type="date"
                    className={styles.scheduleInput}
                    value={item.due_date || ""}
                    onChange={(e) =>
                      void updateItemSchedule(
                        item,
                        e.target.value,
                        item.due_time || "",
                      )
                    }
                    aria-label="Item date"
                  />
                  <input
                    type="time"
                    className={styles.scheduleInput}
                    value={item.due_time || ""}
                    onChange={(e) =>
                      void updateItemSchedule(
                        item,
                        item.due_date || "",
                        e.target.value,
                      )
                    }
                    aria-label="Item time"
                  />
                  {(item.due_date || item.due_time) && (
                    <button
                      type="button"
                      className={styles.clearChip}
                      onClick={() => void updateItemSchedule(item, "", "")}
                    >
                      Clear
                    </button>
                  )}
                </div>
              ) : null}
            </li>
          );
        })}
      </ul>

      <form
        className={styles.addBlock}
        onSubmit={(e) => void addItem(e)}
        id={formId}
      >
        <div className={styles.addRow}>
          <input
            ref={addRef}
            className={styles.input}
            value={newItem}
            onChange={(e) => setNewItem(e.target.value)}
            placeholder="Add an item"
            aria-label="New item"
            enterKeyHint="done"
          />
          <button
            type="submit"
            className={styles.primaryBtn}
            disabled={saving || !newItem.trim()}
          >
            Add
          </button>
        </div>
        <div className={styles.itemSchedule}>
          <input
            type="date"
            className={styles.scheduleInput}
            value={newItemDate}
            onChange={(e) => setNewItemDate(e.target.value)}
            aria-label="New item date"
          />
          <input
            type="time"
            className={styles.scheduleInput}
            value={newItemTime}
            onChange={(e) => setNewItemTime(e.target.value)}
            aria-label="New item time"
          />
        </div>
      </form>

      <div className={styles.editorBar}>
        <button
          type="button"
          className={styles.dangerGhost}
          disabled={saving}
          onClick={() => void removeList()}
        >
          {list ? "Delete list" : "Discard"}
        </button>
        {metaDirty ? (
          <button
            type="button"
            className={styles.primaryBtn}
            disabled={saving}
            onClick={() => void saveMeta()}
          >
            {saving ? "Saving…" : "Save"}
          </button>
        ) : (
          <span className={styles.saveHintMuted}>
            {list
              ? repeating
                ? "Structure syncs to later copies"
                : "Changes sync automatically"
              : "Add an item or save schedule to create"}
          </span>
        )}
      </div>
    </div>
  );
}

function BackIcon() {
  return (
    <svg width="18" height="18" viewBox="0 0 24 24" fill="none" aria-hidden>
      <path
        d="M15 18l-6-6 6-6"
        stroke="currentColor"
        strokeWidth="2"
        strokeLinecap="round"
        strokeLinejoin="round"
      />
    </svg>
  );
}

function PlusIcon() {
  return (
    <svg width="18" height="18" viewBox="0 0 24 24" fill="none" aria-hidden>
      <path
        d="M12 5v14M5 12h14"
        stroke="currentColor"
        strokeWidth="2.2"
        strokeLinecap="round"
      />
    </svg>
  );
}

function MoonIcon() {
  return (
    <svg width="18" height="18" viewBox="0 0 24 24" fill="none" aria-hidden>
      <path
        d="M21 14.5A8.5 8.5 0 1 1 9.5 3a7 7 0 0 0 11.5 11.5z"
        stroke="currentColor"
        strokeWidth="1.8"
        strokeLinejoin="round"
      />
    </svg>
  );
}

function SunIcon() {
  return (
    <svg width="18" height="18" viewBox="0 0 24 24" fill="none" aria-hidden>
      <circle cx="12" cy="12" r="4" stroke="currentColor" strokeWidth="1.8" />
      <path
        d="M12 2v2M12 20v2M4.9 4.9l1.4 1.4M17.7 17.7l1.4 1.4M2 12h2M20 12h2M4.9 19.1l1.4-1.4M17.7 6.3l1.4-1.4"
        stroke="currentColor"
        strokeWidth="1.8"
        strokeLinecap="round"
      />
    </svg>
  );
}

function CheckIcon() {
  return (
    <svg width="14" height="14" viewBox="0 0 24 24" fill="none" aria-hidden>
      <path
        d="M5 12.5l5 5L19 7"
        stroke="currentColor"
        strokeWidth="2.6"
        strokeLinecap="round"
        strokeLinejoin="round"
      />
    </svg>
  );
}

function CloseIcon() {
  return (
    <svg width="16" height="16" viewBox="0 0 24 24" fill="none" aria-hidden>
      <path
        d="M6 6l12 12M18 6L6 18"
        stroke="currentColor"
        strokeWidth="2"
        strokeLinecap="round"
      />
    </svg>
  );
}

function ClockIcon() {
  return (
    <svg width="16" height="16" viewBox="0 0 24 24" fill="none" aria-hidden>
      <circle cx="12" cy="12" r="8" stroke="currentColor" strokeWidth="1.8" />
      <path
        d="M12 8v4.5l2.5 1.5"
        stroke="currentColor"
        strokeWidth="1.8"
        strokeLinecap="round"
        strokeLinejoin="round"
      />
    </svg>
  );
}
