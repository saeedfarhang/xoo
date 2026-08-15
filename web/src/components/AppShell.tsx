"use client";

import {
  useCallback,
  useEffect,
  useId,
  useMemo,
  useRef,
  useState,
  type FormEvent,
} from "react";
import {
  client,
  getSessionToken,
  type ApplyScope,
  type Checklist,
  type ChecklistInput,
  type ChecklistItem,
  type Me,
  type Note,
  type NotifyOffset,
  type RepeatRule,
  type SeriesMember,
} from "@/lib/api";
import { AccountSettings } from "@/components/AccountSettings";
import { ActionSheet } from "@/components/ActionSheet";
import { LoginGate } from "@/components/LoginGate";
import { MarkdownEditor, type MarkdownEditorHandle } from "@/components/MarkdownEditor";
import { MarkdownBody, markdownPreview } from "@/components/MarkdownBody";
import {
  applyTelegramChrome,
  getWebApp,
  hapticImpact,
  hapticNotify,
  hapticSelect,
} from "@/lib/telegram";
import { useTheme } from "@/lib/theme";
import styles from "./AppShell.module.css";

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

type Tab = "notes" | "checklists";
type View =
  | { kind: "list" }
  | { kind: "note"; id: string | "new" }
  | { kind: "checklist"; id: string | "new" };

function useKeyboardInset() {
  useEffect(() => {
    const root = document.documentElement;
    const apply = () => {
      const vv = window.visualViewport;
      if (!vv) {
        root.style.setProperty("--kb", "0px");
        return;
      }
      const inset = Math.max(0, window.innerHeight - vv.height - vv.offsetTop);
      root.style.setProperty("--kb", `${Math.round(inset)}px`);
    };
    apply();
    window.visualViewport?.addEventListener("resize", apply);
    window.visualViewport?.addEventListener("scroll", apply);
    window.addEventListener("resize", apply);
    return () => {
      window.visualViewport?.removeEventListener("resize", apply);
      window.visualViewport?.removeEventListener("scroll", apply);
      window.removeEventListener("resize", apply);
      root.style.setProperty("--kb", "0px");
    };
  }, []);
}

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

const WEEKDAY_LABELS = [
  "Sun",
  "Mon",
  "Tue",
  "Wed",
  "Thu",
  "Fri",
  "Sat",
] as const;

const DURATION_PRESETS: { days: number; label: string }[] = [
  { days: 7, label: "1 week" },
  { days: 14, label: "2 weeks" },
  { days: 30, label: "1 month" },
  { days: 90, label: "3 months" },
  { days: 180, label: "6 months" },
  { days: 365, label: "1 year" },
];

function ordinal(n: number): string {
  const v = n % 100;
  if (v >= 11 && v <= 13) return `${n}th`;
  switch (n % 10) {
    case 1:
      return `${n}st`;
    case 2:
      return `${n}nd`;
    case 3:
      return `${n}rd`;
    default:
      return `${n}th`;
  }
}

function formatDueChip(
  dueDate?: string | null,
  dueTime?: string | null,
): string {
  const parts: string[] = [];
  if (dueDate) {
    const d = new Date(`${dueDate}T12:00:00`);
    if (!Number.isNaN(d.getTime())) {
      parts.push(
        d.toLocaleDateString(undefined, {
          weekday: "short",
          month: "short",
          day: "numeric",
        }),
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
  if (rule === "monthly") {
    const src = c.due_date || c.occurrence_date;
    if (src) {
      const n = new Date(`${src}T12:00:00`).getDate();
      if (!Number.isNaN(n)) return `Monthly · ${ordinal(n)}`;
    }
    return "Monthly";
  }
  if (rule === "weekdays") {
    const days = [...(c.repeat_weekdays || [])].sort((a, b) => a - b);
    if (days.length === 0) return "Custom";
    return `Custom · ${days.join("·")}`;
  }
  return null;
}

function localToday(): string {
  const d = new Date();
  const y = d.getFullYear();
  const m = String(d.getMonth() + 1).padStart(2, "0");
  const day = String(d.getDate()).padStart(2, "0");
  return `${y}-${m}-${day}`;
}

function formatOccLabel(date: string): string {
  const today = localToday();
  if (date === today) return "Today";
  const tmr = new Date(`${today}T12:00:00`);
  tmr.setDate(tmr.getDate() + 1);
  const tmrStr = `${tmr.getFullYear()}-${String(tmr.getMonth() + 1).padStart(2, "0")}-${String(tmr.getDate()).padStart(2, "0")}`;
  if (date === tmrStr) return "Tomorrow";
  const d = new Date(`${date}T12:00:00`);
  if (Number.isNaN(d.getTime())) return date;
  return d.toLocaleDateString(undefined, {
    weekday: "short",
    month: "short",
    day: "numeric",
  });
}

function formatOccFull(date: string): string {
  const d = new Date(`${date}T12:00:00`);
  if (Number.isNaN(d.getTime())) return date;
  if (date === localToday()) {
    return `Today · ${d.toLocaleDateString(undefined, { month: "short", day: "numeric" })}`;
  }
  return d.toLocaleDateString(undefined, {
    weekday: "long",
    month: "short",
    day: "numeric",
  });
}

function LinkedDayNav({
  members,
  skipped,
  currentId,
  currentDate,
  onOpen,
  onRestore,
}: {
  members: SeriesMember[];
  skipped: string[];
  currentId: string;
  currentDate?: string | null;
  onOpen: (id: string) => void;
  onRestore: (date: string) => Promise<void>;
}) {
  const scrollerRef = useRef<HTMLDivElement>(null);
  const selectedRef = useRef<HTMLButtonElement>(null);
  const today = localToday();
  const showArrows = members.length + skipped.length > 5;

  useEffect(() => {
    selectedRef.current?.scrollIntoView({
      inline: "center",
      block: "nearest",
      behavior: "smooth",
    });
  }, [currentId, members.length]);

  const scrollPage = (dir: -1 | 1) => {
    const el = scrollerRef.current;
    if (!el) return;
    el.scrollBy({
      left: dir * Math.max(160, el.clientWidth * 0.72),
      behavior: "smooth",
    });
  };

  let lastMonth = "";

  return (
    <div className={styles.dayNav}>
      <div className={styles.dayMeta}>
        <span className={styles.dayMetaDate}>
          {currentDate ? formatOccFull(currentDate) : "Linked days"}
        </span>
        <span className={styles.dayMetaCount}>
          {members.findIndex((m) => m.id === currentId) + 1 || "–"}/
          {members.length}
        </span>
      </div>
      <div className={styles.dayNavRow}>
        {showArrows ? (
          <button
            type="button"
            className={styles.dayNavArrow}
            aria-label="Earlier days"
            onClick={() => scrollPage(-1)}
          >
            <ChevronIcon dir="left" />
          </button>
        ) : null}
        <div
          ref={scrollerRef}
          className={styles.dayStrip}
          role="tablist"
          aria-label="Linked days"
        >
          {members.map((m) => {
            const d = new Date(`${m.occurrence_date}T12:00:00`);
            const monthKey = Number.isNaN(d.getTime())
              ? ""
              : `${d.getFullYear()}-${d.getMonth()}`;
            const showMonth = Boolean(monthKey) && monthKey !== lastMonth;
            if (monthKey) lastMonth = monthKey;
            const selected = m.id === currentId;
            return (
              <span key={m.id} className={styles.dayTabWrap}>
                {showMonth ? (
                  <span className={styles.dayMonthMark}>
                    {d.toLocaleDateString(undefined, { month: "short" })}
                  </span>
                ) : (
                  <span className={styles.dayMonthMark} aria-hidden>
                    {"\u00a0"}
                  </span>
                )}
                <button
                  ref={selected ? selectedRef : undefined}
                  type="button"
                  role="tab"
                  aria-selected={selected}
                  className={`${styles.dayTab} ${selected ? styles.dayTabOn : ""} ${
                    m.occurrence_date === today ? styles.dayTabToday : ""
                  }`}
                  onClick={() => {
                    if (!selected) onOpen(m.id);
                  }}
                >
                  <span className={styles.dayTabWeek}>
                    {Number.isNaN(d.getTime())
                      ? "—"
                      : d.toLocaleDateString(undefined, { weekday: "short" })}
                  </span>
                  <span className={styles.dayTabNum}>
                    {Number.isNaN(d.getTime()) ? "–" : d.getDate()}
                  </span>
                </button>
              </span>
            );
          })}
          {skipped.map((date) => {
            const d = new Date(`${date}T12:00:00`);
            return (
              <button
                key={`skip-${date}`}
                type="button"
                className={`${styles.dayTab} ${styles.dayTabSkip}`}
                onClick={() => void onRestore(date)}
              >
                <span className={styles.dayTabWeek}>Skip</span>
                <span className={styles.dayTabNum}>
                  {Number.isNaN(d.getTime()) ? "–" : d.getDate()}
                </span>
              </button>
            );
          })}
        </div>
        {showArrows ? (
          <button
            type="button"
            className={styles.dayNavArrow}
            aria-label="Later days"
            onClick={() => scrollPage(1)}
          >
            <ChevronIcon dir="right" />
          </button>
        ) : null}
      </div>
    </div>
  );
}

function collapseChecklists(lists: Checklist[]): Checklist[] {
  const today = localToday();
  const order: string[] = [];
  const byKey = new Map<string, { pick: Checklist; score: number }>();
  for (const c of lists) {
    const key = c.series_id || c.id;
    let score = 0;
    if (c.occurrence_date) {
      if (c.occurrence_date === today) score = 3;
      else if (c.occurrence_date > today) score = 2;
      else score = 1;
    }
    const existing = byKey.get(key);
    if (existing) {
      const better =
        score > existing.score ||
        (score === existing.score &&
          !!c.occurrence_date &&
          (!existing.pick.occurrence_date ||
            c.occurrence_date < existing.pick.occurrence_date));
      if (better) {
        existing.pick = c;
        existing.score = score;
      }
      continue;
    }
    order.push(key);
    byKey.set(key, { pick: c, score });
  }
  return order.map((k) => byKey.get(k)!.pick);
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
  const [authed, setAuthed] = useState(false);
  const [authChecked, setAuthChecked] = useState(false);
  const [me, setMe] = useState<Me | null>(null);
  const [showAccount, setShowAccount] = useState(false);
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
      const [profile, n, c] = await Promise.all([
        client.me(),
        client.listNotes(),
        client.listChecklists(),
      ]);
      setMe(profile);
      setUserLabel(
        profile.first_name || profile.username || `User ${profile.id}`,
      );
      setNotes(n);
      setChecklists(c);
      setAuthed(true);
    } catch (e) {
      const msg = e instanceof Error ? e.message : "Failed to load";
      if (
        msg.includes("missing auth") ||
        msg.includes("invalid session") ||
        msg.includes("invalid telegram") ||
        msg.includes("telegram login expired") ||
        msg.includes("Unauthorized")
      ) {
        setAuthed(false);
        setMe(null);
      }
      setError(msg);
    } finally {
      setLoading(false);
      setAuthChecked(true);
    }
  }, []);

  useEffect(() => {
    const hasLink =
      typeof window !== "undefined" &&
      new URLSearchParams(window.location.search).has("tg_auth");
    if (hasLink) {
      setAuthed(false);
      setLoading(false);
      setAuthChecked(true);
      return;
    }
    if (getSessionToken() || process.env.NEXT_PUBLIC_DEV_MODE === "true") {
      void refresh();
    } else {
      setLoading(false);
      setAuthChecked(true);
    }
  }, [refresh]);

  useEffect(() => {
    applyTelegramChrome(theme);
  }, [theme]);

  const onAuthed = useCallback(
    (profile?: Me) => {
      setAuthed(true);
      if (profile) {
        setMe(profile);
        setUserLabel(
          profile.first_name || profile.username || `User ${profile.id}`,
        );
      }
      setLoading(true);
      void refresh();
    },
    [refresh],
  );

  const onSignedOut = useCallback(() => {
    setAuthed(false);
    setMe(null);
    setShowAccount(false);
    setNotes([]);
    setChecklists([]);
    setUserLabel("");
    setError(null);
  }, []);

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

  if (!authChecked) {
    return (
      <div className={styles.shell}>
        <main className={styles.main}>
          <p className={styles.empty}>Loading…</p>
        </main>
      </div>
    );
  }

  if (!authed) {
    return <LoginGate onAuthed={onAuthed} />;
  }

  if (showAccount && me) {
    return (
      <div className={styles.shell}>
        <header className={styles.header}>
          <button
            type="button"
            className={styles.backBtn}
            onClick={() => setShowAccount(false)}
            aria-label="Back"
          >
            <BackIcon />
            <span>Back</span>
          </button>
          <button
            type="button"
            className={styles.themeBtn}
            onClick={() => {
              hapticImpact("soft");
              toggle();
            }}
            aria-label={
              theme === "dark" ? "Switch to light mode" : "Switch to dark mode"
            }
          >
            {theme === "dark" ? <SunIcon /> : <MoonIcon />}
          </button>
        </header>
        <AccountSettings
          me={me}
          onClose={() => setShowAccount(false)}
          onUpdated={(m) => {
            setMe(m);
            setUserLabel(m.first_name || m.username || `User ${m.id}`);
          }}
          onSignedOut={onSignedOut}
        />
      </div>
    );
  }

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
          <button
            type="button"
            className={styles.brand}
            onClick={() => {
              hapticSelect();
              setShowAccount(true);
            }}
            aria-label="Open account settings"
          >
            <span className={styles.brandMark} aria-hidden />
            <div className={styles.brandText}>
              <span className={styles.brandName}>Biblique</span>
              {userLabel ? (
                <span className={styles.brandSub}>{userLabel}</span>
              ) : null}
            </div>
          </button>
        )}
        <button
          type="button"
          className={styles.themeBtn}
          onClick={() => {
            hapticImpact("soft");
            toggle();
          }}
          aria-label={
            theme === "dark" ? "Switch to light mode" : "Switch to dark mode"
          }
          title={theme === "dark" ? "Light mode" : "Dark mode"}
        >
          {theme === "dark" ? <SunIcon /> : <MoonIcon />}
        </button>
      </header>

      {!inEditor ? (
        <div className={styles.tabs} role="tablist" aria-label="Sections">
          <div className={styles.tabThumb} data-active={tab} aria-hidden />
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
            onCreated={(note) => {
              setNotes((prev) => [note, ...prev.filter((n) => n.id !== note.id)]);
              setView({ kind: "note", id: note.id });
            }}
            onSynced={(note) => {
              setNotes((prev) => [note, ...prev.filter((n) => n.id !== note.id)]);
            }}
            onBack={(note) => {
              if (note) {
                setNotes((prev) => [
                  note,
                  ...prev.filter((n) => n.id !== note.id),
                ]);
              }
              setView({ kind: "list" });
            }}
            onDeleted={(noteId) => {
              setNotes((prev) => prev.filter((n) => n.id !== noteId));
              setView({ kind: "list" });
            }}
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
            onOpen={(id) => setView({ kind: "checklist", id })}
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
                    <p className={styles.listTitle}>{n.title || "Untitled"}</p>
                    <time className={styles.listTime} dateTime={n.updated_at}>
                      {formatRelative(n.updated_at)}
                    </time>
                  </div>
                  <p className={styles.notePreviewLine}>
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
  const rows = collapseChecklists(checklists);
  const [selecting, setSelecting] = useState(false);
  const [selected, setSelected] = useState<Set<string>>(new Set());
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState<string | null>(null);
  const [deleteOpen, setDeleteOpen] = useState(false);

  const exitSelect = () => {
    setSelecting(false);
    setSelected(new Set());
    setError(null);
    setDeleteOpen(false);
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

  const allSelected = rows.length > 0 && selected.size === rows.length;

  const toggleSelectAll = () => {
    if (allSelected) {
      setSelected(new Set());
    } else {
      setSelected(new Set(rows.map((c) => c.id)));
    }
    hapticSelect();
  };

  const deleteSelected = async (scope: ApplyScope) => {
    const ids = [...selected];
    if (ids.length === 0) return;
    setBusy(true);
    setError(null);
    setDeleteOpen(false);
    try {
      await client.deleteChecklists(ids, scope);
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

  const hasSeries = [...selected].some((id) =>
    rows.find((r) => r.id === id && r.series_id),
  );

  return (
    <section className={styles.section}>
      <div className={styles.toolbar}>
        <h2>
          {selecting
            ? `${selected.size} selected`
            : rows.length === 0
              ? "Checklists"
              : `${rows.length} list${rows.length === 1 ? "" : "s"}`}
        </h2>
        {rows.length > 0 ? (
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

      {rows.length === 0 ? (
        <EmptyState
          title="No lists yet"
          body="Daily tasks, shopping, reminders — start with a checklist."
          actionLabel="New list"
          onAction={onCreate}
        />
      ) : (
        <ul className={styles.list}>
          {rows.map((c, i) => {
            const items = c.items || [];
            const done = items.filter((item) => item.done).length;
            const total = items.length;
            const pct = total === 0 ? 0 : Math.round((done / total) * 100);
            const isOn = selected.has(c.id);
            const when = c.occurrence_date
              ? formatOccLabel(c.occurrence_date)
              : formatRelative(c.updated_at);
            return (
              <li
                key={c.series_id || c.id}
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
                        {when}
                      </time>
                    </div>
                    {(formatRepeatBadge(c) ||
                      formatDueChip(c.due_date) ||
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
                        {c.repeat_rule &&
                        c.repeat_rule !== "none" &&
                        c.due_date ? (
                          <span className={styles.badgeMuted}>
                            From {formatDueChip(c.due_date)}
                          </span>
                        ) : null}
                        {!c.occurrence_date && formatDueChip(c.due_date) ? (
                          <span className={styles.badgeMuted}>
                            {formatDueChip(c.due_date)}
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
          onClick={() => setDeleteOpen(true)}
          disabled={busy}
          aria-label="Delete selected"
        >
          <CloseIcon />
          <span>{busy ? "Deleting…" : `Delete ${selected.size}`}</span>
        </button>
      ) : rows.length > 0 && !selecting ? (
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

      <ActionSheet
        open={deleteOpen}
        title="Delete lists"
        message={
          hasSeries
            ? "Repeating lists can skip one day or remove linked days."
            : "This cannot be undone."
        }
        actions={
          hasSeries
            ? [
                {
                  id: "this",
                  label: "This occurrence only",
                  hint: "Skip that day. Other days stay.",
                },
                {
                  id: "future",
                  label: "This and later",
                  hint: "Stop the series from this day on.",
                  danger: true,
                },
                {
                  id: "series",
                  label: "Entire series",
                  hint: "Delete every linked day.",
                  danger: true,
                },
              ]
            : [{ id: "this", label: "Delete", danger: true }]
        }
        onClose={() => setDeleteOpen(false)}
        onPick={(id) => void deleteSelected(id as ApplyScope)}
      />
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
  onCreated,
  onSynced,
  onBack,
  onCancel,
  onDeleted,
  registerBack,
}: {
  id: string | "new";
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
  const [mode, setMode] = useState<"write" | "preview">("write");
  const [noteId, setNoteId] = useState<string | null>(id === "new" ? null : id);
  const [saving, setSaving] = useState(false);
  const [loading, setLoading] = useState(id !== "new");
  const [error, setError] = useState<string | null>(null);
  const [dirty, setDirty] = useState(false);
  const [status, setStatus] = useState<"idle" | "saving" | "saved" | "error">(
    "idle",
  );
  const [deleteOpen, setDeleteOpen] = useState(false);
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
          n = await client.createNote(nextTitle || "Untitled", nextBody);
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
  }, [onCreated, onSynced]);

  const scheduleSave = useCallback(() => {
    if (saveTimer.current) window.clearTimeout(saveTimer.current);
    saveTimer.current = window.setTimeout(() => {
      void persist();
    }, 650);
  }, [persist]);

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

  if (loading) {
    return <ListSkeleton />;
  }

  const statusLabel =
    status === "saving" || saving
      ? "Saving…"
      : status === "saved" && !dirty
        ? "Saved"
        : dirty
          ? "Editing"
          : "";

  return (
    <div className={styles.notePad} data-mode={mode}>
      {error ? (
        <p className={styles.error} role="alert">
          {error}
        </p>
      ) : null}

      <div className={styles.noteChrome}>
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
          readOnly={mode === "preview"}
        />
        <div className={styles.noteTools}>
          <span className={styles.noteStatus} aria-live="polite">
            {statusLabel}
          </span>
          <div className={styles.mdMode} role="tablist" aria-label="Note mode">
            <button
              type="button"
              role="tab"
              aria-selected={mode === "write"}
              className={`${styles.mdModeBtn} ${mode === "write" ? styles.mdModeBtnActive : ""}`}
              onClick={() => {
                hapticSelect();
                setMode("write");
                window.setTimeout(() => bodyRef.current?.focus(), 40);
              }}
            >
              Edit
            </button>
            <button
              type="button"
              role="tab"
              aria-selected={mode === "preview"}
              className={`${styles.mdModeBtn} ${mode === "preview" ? styles.mdModeBtnActive : ""}`}
              onClick={() => {
                hapticSelect();
                setMode("preview");
              }}
            >
              Read
            </button>
          </div>
        </div>
      </div>

      {mode === "write" ? (
        <MarkdownEditor
          ref={bodyRef}
          value={body}
          onChange={(next) => {
            setBody(next);
            markDirty(title, next);
          }}
          placeholder="Start writing — use the bar for headings, lists, and emphasis."
        />
      ) : (
        <div className={styles.noteRead} aria-label="Reading note">
          <MarkdownBody source={body} />
        </div>
      )}

      <div className={styles.noteFooter}>
        <button
          type="button"
          className={styles.dangerGhost}
          disabled={saving}
          onClick={() => {
            if (!noteId) onCancel();
            else setDeleteOpen(true);
          }}
        >
          {noteId ? "Delete" : "Discard"}
        </button>
      </div>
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

function ChecklistEditor({
  id,
  onBack,
  onCancel,
  onOpen,
  registerBack,
}: {
  id: string | "new";
  onBack: () => Promise<void>;
  onCancel: () => void;
  onOpen: (id: string) => void;
  registerBack: (fn: (() => void) | null) => void;
}) {
  const [title, setTitle] = useState("");
  const [list, setList] = useState<Checklist | null>(null);
  const [items, setItems] = useState<ChecklistItem[]>([]);
  const [dueDate, setDueDate] = useState("");
  const [showDue, setShowDue] = useState(false);
  const [repeatRule, setRepeatRule] = useState<RepeatRule>("none");
  const [weekdays, setWeekdays] = useState<number[]>([]);
  const [monthDays, setMonthDays] = useState<number[]>([]);
  const [durationDays, setDurationDays] = useState(30);
  const [notifyEnabled, setNotifyEnabled] = useState(false);
  const [notifyOffsets, setNotifyOffsets] = useState<NotifyOffset[]>([
    "at_due",
  ]);
  const [applyScope, setApplyScope] = useState<ApplyScope>("future");
  const [deleteOpen, setDeleteOpen] = useState(false);
  const [stopOpen, setStopOpen] = useState(false);
  const [newItem, setNewItem] = useState("");
  const [newItemTime, setNewItemTime] = useState("");
  const [showNewItemDue, setShowNewItemDue] = useState(false);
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
    setShowDue(!!c.due_date || (c.repeat_rule || "none") !== "none");
    setRepeatRule(c.repeat_rule || "none");
    const days = c.repeat_weekdays || [];
    if ((c.repeat_rule || "none") === "weekdays") {
      setMonthDays(days);
      setWeekdays([]);
    } else {
      setWeekdays(days);
      setMonthDays([]);
    }
    setDurationDays(c.repeat_horizon > 0 ? c.repeat_horizon : 30);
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
      clear_due_date: !dueDate,
      clear_due_time: true,
      repeat_rule: repeatRule,
      repeat_weekdays:
        repeatRule === "weekly"
          ? weekdays
          : repeatRule === "weekdays"
            ? monthDays
            : [],
      repeat_horizon: durationDays,
      notify_enabled: notifyEnabled,
      notify_offsets: notifyEnabled ? offsets : [],
      notify_tz: browserTZ(),
      apply_scope: applyScope,
    };
  }, [
    title,
    dueDate,
    repeatRule,
    weekdays,
    monthDays,
    durationDays,
    notifyEnabled,
    notifyOffsets,
    applyScope,
  ]);

  const ensureList = useCallback(async (): Promise<Checklist> => {
    if (list) return list;
    const c = await client.createChecklist(buildMetaInput());
    applyList(c);
    return c;
  }, [list, buildMetaInput]);

  useEffect(() => {
    if (id === "new") {
      setLoading(false);
      const t = window.setTimeout(() => titleRef.current?.focus(), 80);
      return () => window.clearTimeout(t);
    }
    setLoading(true);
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
      const timed = Boolean(newItemTime);
      const item = await client.addItem(current.id, {
        text,
        due_time: newItemTime || undefined,
        clear_due_date: true,
        clear_due_time: !newItemTime,
        apply_scope: applyScope,
      });
      if (timed) {
        const offsets =
          notifyOffsets.length > 0 ? notifyOffsets : (["at_due"] as NotifyOffset[]);
        if (!dueDate) setDueDate(localToday());
        setNotifyEnabled(true);
        setNotifyOffsets(offsets);
        const updated = await client.updateChecklist(current.id, {
          ...buildMetaInput(),
          due_date: dueDate || localToday(),
          notify_enabled: true,
          notify_offsets: offsets,
        });
        applyList(updated);
      } else {
        const refreshed = await client.getChecklist(current.id);
        applyList(refreshed);
      }
      setItems((prev) => {
        if (prev.some((i) => i.id === item.id)) return prev;
        return [...prev, item];
      });
      setNewItem("");
      setNewItemTime("");
      setShowNewItemDue(false);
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
      await client.updateItem(list.id, item.id, {
        text,
        apply_scope: applyScope,
      });
    } catch (e) {
      setItems((prev) =>
        prev.map((i) => (i.id === item.id ? { ...i, text: item.text } : i)),
      );
      setError(e instanceof Error ? e.message : "Update failed");
    }
  };

  const updateItemSchedule = async (item: ChecklistItem, nextTime: string) => {
    if (!list) return;
    setItems((prev) =>
      prev.map((i) =>
        i.id === item.id
          ? {
              ...i,
              due_date: null,
              due_time: nextTime || null,
            }
          : i,
      ),
    );
    try {
      const updated = await client.updateItem(list.id, item.id, {
        due_time: nextTime || undefined,
        clear_due_date: true,
        clear_due_time: !nextTime,
        apply_scope: applyScope,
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
      await client.deleteItem(list.id, itemId, applyScope);
    } catch (e) {
      setItems(prev);
      setError(e instanceof Error ? e.message : "Delete failed");
    }
  };

  const removeList = async (scope: ApplyScope = "this") => {
    if (!list) {
      onCancel();
      return;
    }
    setDeleteOpen(false);
    setSaving(true);
    try {
      await client.deleteChecklist(list.id, scope);
      hapticNotify("success");
      await onBack();
    } catch (e) {
      hapticNotify("error");
      setError(e instanceof Error ? e.message : "Delete failed");
      setSaving(false);
    }
  };

  const requestDelete = () => {
    if (!list) {
      onCancel();
      return;
    }
    setDeleteOpen(true);
  };

  const toggleWeekday = (day: number) => {
    setMetaDirty(true);
    setWeekdays((prev) => {
      if (prev.includes(day)) return prev.filter((d) => d !== day);
      return [...prev, day].sort((a, b) => a - b);
    });
  };

  const toggleMonthDay = (day: number) => {
    setMetaDirty(true);
    setMonthDays((prev) => {
      if (prev.includes(day)) return prev.filter((d) => d !== day);
      return [...prev, day].sort((a, b) => a - b);
    });
  };

  const setRule = (rule: RepeatRule) => {
    if (
      rule === "none" &&
      list?.series_id &&
      (list.repeat_rule || "none") !== "none"
    ) {
      setStopOpen(true);
      return;
    }
    setMetaDirty(true);
    setRepeatRule(rule);
    if (rule !== "none") {
      setShowDue(true);
      if (!dueDate) setDueDate(localToday());
    }
    if (rule === "weekly" && weekdays.length === 0) {
      const base = dueDate || localToday();
      setWeekdays([new Date(`${base}T12:00:00`).getDay()]);
    }
    if (rule === "weekdays" && monthDays.length === 0) {
      const base = dueDate || localToday();
      setMonthDays([new Date(`${base}T12:00:00`).getDate()]);
    }
    if (rule === "weekdays") {
      setWeekdays([]);
    }
    if (rule === "weekly") {
      setMonthDays([]);
    }
  };

  const stopRepeat = async (scope: ApplyScope) => {
    setStopOpen(false);
    setSaving(true);
    setError(null);
    try {
      const current = await ensureList();
      const c = await client.updateChecklist(current.id, {
        ...buildMetaInput(),
        repeat_rule: "none",
        apply_scope: scope,
      });
      applyList(c);
      hapticNotify("success");
    } catch (e) {
      hapticNotify("error");
      setError(e instanceof Error ? e.message : "Save failed");
    } finally {
      setSaving(false);
    }
  };

  const applyPreset = (
    kind: "daily" | "shopping" | "reminder" | "weekly" | "monthly",
  ) => {
    setMetaDirty(true);
    if (kind === "daily") {
      setRepeatRule("daily");
      setShowDue(true);
      if (!dueDate) setDueDate(localToday());
      if (!title.trim()) setTitle("Daily tasks");
    } else if (kind === "shopping") {
      setRepeatRule("none");
      if (!title.trim()) setTitle("Shopping");
    } else if (kind === "reminder") {
      setRepeatRule("none");
      setShowDue(true);
      if (!dueDate) setDueDate(localToday());
      setNotifyEnabled(true);
      if (!title.trim()) setTitle("Reminder");
    } else if (kind === "monthly") {
      setRepeatRule("monthly");
      setShowDue(true);
      if (!dueDate) setDueDate(localToday());
      setDurationDays(365);
      if (!title.trim()) setTitle("Monthly list");
    } else {
      setRepeatRule("weekly");
      setShowDue(true);
      const base = dueDate || localToday();
      setDueDate(base);
      setWeekdays([new Date(`${base}T12:00:00`).getDay()]);
      if (!title.trim()) setTitle("Weekly list");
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

      {id === "new" && !list ? (
        <div className={styles.presetRow} role="group" aria-label="Start from">
          {(
            [
              ["daily", "Daily"],
              ["shopping", "Shopping"],
              ["reminder", "Reminder"],
              ["weekly", "Weekly"],
              ["monthly", "Monthly"],
            ] as const
          ).map(([kind, label]) => (
            <button
              key={kind}
              type="button"
              className={styles.presetChip}
              onClick={() => applyPreset(kind)}
            >
              {label}
            </button>
          ))}
        </div>
      ) : null}

      {list?.series_members && list.series_members.length > 0 ? (
        <LinkedDayNav
          members={list.series_members}
          skipped={list.skipped_dates || []}
          currentId={list.id}
          currentDate={list.occurrence_date}
          onOpen={onOpen}
          onRestore={async (date) => {
            try {
              const restored = await client.restoreSeriesDay(list.id, date);
              onOpen(restored.id);
            } catch (e) {
              setError(
                e instanceof Error ? e.message : "Could not restore day",
              );
            }
          }}
        />
      ) : null}

      {repeating || list?.series_id ? (
        <div className={styles.applyCard}>
          <div className={styles.applySeg} role="group" aria-label="Apply to">
            {(
              [
                ["this", "This day"],
                ["future", "This and later"],
                ["series", "All days"],
              ] as const
            ).map(([value, label]) => (
              <button
                key={value}
                type="button"
                className={`${styles.repeatBtn} ${applyScope === value ? styles.repeatBtnOn : ""}`}
                onClick={() => setApplyScope(value)}
              >
                {label}
              </button>
            ))}
          </div>
          <p className={styles.scheduleHint}>
            {applyScope === "this"
              ? "Repeat, reminders, and items change on this day only. Checking off stays per day."
              : applyScope === "future"
                ? "Repeat, reminders, and items update this day and later linked days. Checking off stays per day."
                : "Repeat, reminders, and items update every linked day. Checking off stays per day."}
          </p>
        </div>
      ) : null}

      <div className={styles.scheduleCard}>
        {showDue ? (
          <div className={styles.scheduleRow}>
            <label className={styles.scheduleField}>
              <span>{repeating ? "Start date" : "Date"}</span>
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
            {repeating ? null : (
              <button
                type="button"
                className={styles.clearChip}
                onClick={() => {
                  setDueDate("");
                  setShowDue(false);
                  setMetaDirty(true);
                }}
              >
                Clear
              </button>
            )}
          </div>
        ) : (
          <button
            type="button"
            className={styles.revealSchedule}
            onClick={() => {
              hapticSelect();
              setShowDue(true);
            }}
          >
            <ClockIcon />
            <span>Add date</span>
          </button>
        )}

        <div className={styles.repeatSeg} role="group" aria-label="Repeat">
          {(
            [
              ["none", "Off"],
              ["daily", "Daily"],
              ["weekly", "Weekly"],
              ["monthly", "Monthly"],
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

        {repeatRule === "weekly" ? (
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
        ) : null}

        {repeatRule === "monthly" && dueDate ? (
          <p className={styles.scheduleHint}>
            Repeats on the {ordinal(new Date(`${dueDate}T12:00:00`).getDate())}{" "}
            of each month. Shorter months use the last day.
          </p>
        ) : null}

        {repeatRule === "weekdays" ? (
          <>
            <div
              className={styles.monthDayRow}
              role="group"
              aria-label="Days of month"
            >
              {Array.from({ length: 31 }, (_, i) => i + 1).map((day) => (
                <button
                  key={day}
                  type="button"
                  className={`${styles.weekdayBtn} ${monthDays.includes(day) ? styles.weekdayBtnOn : ""}`}
                  onClick={() => toggleMonthDay(day)}
                  aria-pressed={monthDays.includes(day)}
                >
                  {day}
                </button>
              ))}
            </div>
            <p className={styles.scheduleHint}>
              Pick days of the month. 29–31 fall on the last day in shorter
              months.
            </p>
          </>
        ) : null}

        {repeating ? (
          <div className={styles.durationBlock}>
            <p className={styles.scheduleHint}>How long should this repeat?</p>
            <div
              className={styles.durationRow}
              role="group"
              aria-label="Duration"
            >
              {DURATION_PRESETS.map(({ days, label }) => (
                <button
                  key={days}
                  type="button"
                  className={`${styles.notifyChip} ${durationDays === days ? styles.notifyChipOn : ""}`}
                  aria-pressed={durationDays === days}
                  onClick={() => {
                    setDurationDays(days);
                    setMetaDirty(true);
                  }}
                >
                  {label}
                </button>
              ))}
            </div>
          </div>
        ) : null}

        <div className={styles.notifyBlock}>
          <label className={styles.notifyToggle}>
            <input
              type="checkbox"
              checked={notifyEnabled}
              onChange={(e) => {
                const on = e.target.checked;
                const offsets =
                  on && notifyOffsets.length === 0
                    ? (["at_due"] as NotifyOffset[])
                    : notifyOffsets;
                setNotifyEnabled(on);
                if (on && notifyOffsets.length === 0) {
                  setNotifyOffsets(["at_due"]);
                }
                setMetaDirty(true);
                void (async () => {
                  try {
                    const current = await ensureList();
                    const c = await client.updateChecklist(current.id, {
                      ...buildMetaInput(),
                      notify_enabled: on,
                      notify_offsets: on ? offsets : [],
                    });
                    applyList(c);
                  } catch (err) {
                    setError(
                      err instanceof Error ? err.message : "Save failed",
                    );
                  }
                })();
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
                Uses this list&apos;s date and each item&apos;s time. Lists
                without item times notify at 09:00. Done items are skipped.
                Open @biblique_bbot with /start once so Telegram can DM you.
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
          const chip = formatDueChip(null, item.due_time);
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
                  {chip ? (
                    <span className={styles.itemChip}>{chip}</span>
                  ) : null}
                </div>
                <button
                  type="button"
                  className={styles.scheduleToggle}
                  onClick={() =>
                    setScheduleItemId((cur) =>
                      cur === item.id ? null : item.id,
                    )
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
                    type="time"
                    className={styles.scheduleInput}
                    value={item.due_time || ""}
                    onChange={(e) =>
                      void updateItemSchedule(item, e.target.value)
                    }
                    aria-label="Item time"
                  />
                  {item.due_time ? (
                    <button
                      type="button"
                      className={styles.clearChip}
                      onClick={() => void updateItemSchedule(item, "")}
                    >
                      Clear
                    </button>
                  ) : null}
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
            placeholder={
              repeating
                ? applyScope === "this"
                  ? "Add an item (this day)"
                  : applyScope === "future"
                    ? "Add an item (this and later)"
                    : "Add an item (every day)"
                : "Add an item"
            }
            aria-label="New item"
            enterKeyHint="done"
          />
          <button
            type="button"
            className={styles.scheduleToggle}
            onClick={() => {
              hapticSelect();
              setShowNewItemDue((v) => {
                if (v) {
                  setNewItemTime("");
                }
                return !v;
              });
            }}
            aria-label="New item time"
            aria-expanded={showNewItemDue}
            title={showNewItemDue ? "Hide time" : "Add time"}
          >
            <ClockIcon />
          </button>
          <button
            type="submit"
            className={styles.primaryBtn}
            disabled={saving || !newItem.trim()}
          >
            Add
          </button>
        </div>
        {showNewItemDue ? (
          <div className={styles.itemSchedule}>
            <input
              type="time"
              className={styles.scheduleInput}
              value={newItemTime}
              onChange={(e) => setNewItemTime(e.target.value)}
              aria-label="New item time"
            />
            {newItemTime ? (
              <button
                type="button"
                className={styles.clearChip}
                onClick={() => {
                  setNewItemTime("");
                  setShowNewItemDue(false);
                }}
              >
                Clear
              </button>
            ) : null}
          </div>
        ) : null}
      </form>

      <div className={styles.editorBar}>
        <button
          type="button"
          className={styles.dangerGhost}
          disabled={saving}
          onClick={() => requestDelete()}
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
                ? applyScope === "this"
                  ? "Edits stay on this day"
                  : applyScope === "future"
                    ? "Edits apply to this and later days"
                    : "Edits apply to every linked day"
                : "Changes sync automatically"
              : "Add an item or save schedule to create"}
          </span>
        )}
      </div>

      <ActionSheet
        open={deleteOpen}
        title={
          list?.series_id && (list.repeat_rule || "none") !== "none"
            ? "Delete this list?"
            : "Delete this list?"
        }
        message={
          list?.series_id && (list.repeat_rule || "none") !== "none"
            ? "Choose how far the delete should go."
            : "This cannot be undone."
        }
        actions={
          list?.series_id && (list.repeat_rule || "none") !== "none"
            ? [
                {
                  id: "this",
                  label: "Skip this day",
                  hint: "Other days keep repeating.",
                },
                {
                  id: "future",
                  label: "This and later",
                  hint: "Keep past days. Stop new copies.",
                  danger: true,
                },
                {
                  id: "series",
                  label: "Entire series",
                  hint: "Delete every linked day.",
                  danger: true,
                },
              ]
            : [{ id: "this", label: "Delete list", danger: true }]
        }
        onClose={() => setDeleteOpen(false)}
        onPick={(sid) => void removeList(sid as ApplyScope)}
      />
      <ActionSheet
        open={stopOpen}
        title="Turn off repeating?"
        message="Existing days can stay as history, or this list can become a one-off."
        actions={[
          {
            id: "future",
            label: "Keep past days, stop new ones",
          },
          {
            id: "series",
            label: "Keep only this day",
            hint: "Other copies are removed.",
            danger: true,
          },
        ]}
        onClose={() => setStopOpen(false)}
        onPick={(sid) => void stopRepeat(sid as ApplyScope)}
      />
    </div>
  );
}

function ChevronIcon({ dir }: { dir: "left" | "right" }) {
  return (
    <svg width="16" height="16" viewBox="0 0 24 24" fill="none" aria-hidden>
      <path
        d={dir === "left" ? "M14.5 6L8.5 12l6 6" : "M9.5 6l6 6-6 6"}
        stroke="currentColor"
        strokeWidth="2"
        strokeLinecap="round"
        strokeLinejoin="round"
      />
    </svg>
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
