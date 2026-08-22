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
  leadMinutesFromOffsets,
  withLeadMinutes,
  type ApplyScope,
  type Checklist,
  type ChecklistInput,
  type ChecklistItem,
  type NotifyOffset,
  type RepeatRule,
} from "@/lib/api";
import { ActionSheet } from "@/components/ActionSheet";
import { hapticImpact, hapticNotify, hapticSelect } from "@/lib/telegram";
import {
  DURATION_PRESETS,
  NOTIFY_OPTIONS,
  WEEKDAY_LABELS,
  browserTZ,
  formatScheduleSummary,
  localToday,
  ordinal,
} from "./format";
import { ChecklistItemList } from "./ChecklistItemList";
import { ChevronIcon, ClockIcon } from "./icons";
import { LinkedDayNav } from "./LinkedDayNav";
import { ListSkeleton } from "./ListSkeleton";
import { MinuteStepper } from "./MinuteStepper";
import styles from "../AppShell.module.css";

export function ChecklistEditor({
  id,
  workspaceId,
  onBack,
  onCancel,
  onOpen,
  registerBack,
}: {
  id: string | "new";
  workspaceId?: string | null;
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
  const [scheduleOpen, setScheduleOpen] = useState(false);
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
  const notifyPersistTimer = useRef<number | null>(null);
  const notifyPersistGen = useRef(0);
  const savedText = useRef<Map<string, string>>(new Map());

  useEffect(() => {
    listRef.current = list;
  }, [list]);

  const applyList = (c: Checklist) => {
    setList(c);
    setTitle(c.title);
    setItems(c.items || []);
    savedText.current = new Map((c.items || []).map((it) => [it.id, it.text]));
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
      workspace_id: workspaceId || undefined,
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
    workspaceId,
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

  const persistNotify = useCallback(
    async (enabled: boolean, offsets: NotifyOffset[]) => {
      const payload = enabled
        ? offsets.length > 0
          ? offsets
          : (["at_due"] as NotifyOffset[])
        : [];
      const gen = ++notifyPersistGen.current;
      try {
        let current = listRef.current;
        if (!current) {
          current = await client.createChecklist({
            ...buildMetaInput(),
            notify_enabled: enabled,
            notify_offsets: payload,
          });
          if (gen !== notifyPersistGen.current) return;
          applyList(current);
          return;
        }
        const c = await client.updateChecklist(current.id, {
          ...buildMetaInput(),
          notify_enabled: enabled,
          notify_offsets: payload,
        });
        if (gen !== notifyPersistGen.current) return;
        applyList(c);
      } catch (err) {
        if (gen !== notifyPersistGen.current) return;
        setError(err instanceof Error ? err.message : "Save failed");
      }
    },
    [buildMetaInput],
  );

  const queuePersistNotify = (enabled: boolean, offsets: NotifyOffset[]) => {
    if (notifyPersistTimer.current) {
      window.clearTimeout(notifyPersistTimer.current);
    }
    notifyPersistTimer.current = window.setTimeout(() => {
      void persistNotify(enabled, offsets);
    }, 350);
  };

  useEffect(
    () => () => {
      if (notifyPersistTimer.current) {
        window.clearTimeout(notifyPersistTimer.current);
      }
    },
    [],
  );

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

  const editItem = async (
    item: ChecklistItem,
    text: string,
    commit: boolean,
  ) => {
    if (!commit) {
      setItems((prev) =>
        prev.map((i) => (i.id === item.id ? { ...i, text } : i)),
      );
      return;
    }
    const saved = savedText.current.get(item.id) ?? item.text;
    const next = text.trim() || saved;
    setItems((prev) =>
      prev.map((i) => (i.id === item.id ? { ...i, text: next } : i)),
    );
    if (!list || next === saved) return;
    savedText.current.set(item.id, next);
    try {
      await client.updateItem(list.id, item.id, {
        text: next,
        apply_scope: applyScope,
      });
    } catch (e) {
      savedText.current.set(item.id, saved);
      setItems((prev) =>
        prev.map((i) => (i.id === item.id ? { ...i, text: saved } : i)),
      );
      setError(e instanceof Error ? e.message : "Update failed");
    }
  };

  const persistOrder = async (next: ChecklistItem[]) => {
    if (!list) return;
    const ids = next.map((i) => i.id);
    setItems(next.map((it, i) => ({ ...it, position: i })));
    try {
      const updated = await client.reorderItems(list.id, ids, applyScope);
      setItems(updated);
    } catch (e) {
      setError(e instanceof Error ? e.message : "Reorder failed");
      try {
        const refreshed = await client.getChecklist(list.id);
        applyList(refreshed);
      } catch {
        /* keep optimistic order */
      }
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
    if (kind === "shopping") {
      setRepeatRule("none");
      if (!title.trim()) setTitle("Shopping");
      return;
    }
    setScheduleOpen(true);
    if (kind === "daily") {
      setRepeatRule("daily");
      setShowDue(true);
      if (!dueDate) setDueDate(localToday());
      if (!title.trim()) setTitle("Daily tasks");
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
  const scheduleSummary = formatScheduleSummary({
    dueDate,
    repeatRule,
    weekdays,
    monthDays,
    notifyEnabled,
  });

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

      <div className={styles.scheduleCard}>
        <button
          type="button"
          className={styles.scheduleHead}
          aria-expanded={scheduleOpen}
          onClick={() => {
            hapticSelect();
            setScheduleOpen((v) => !v);
          }}
        >
          <ClockIcon />
          <span className={styles.scheduleHeadText}>
            <span className={styles.scheduleHeadLabel}>Schedule</span>
            <span className={styles.scheduleHeadMeta}>
              {scheduleSummary || "Date, repeat & reminders"}
            </span>
          </span>
          <span
            className={`${styles.scheduleChevron} ${scheduleOpen ? styles.scheduleChevronOpen : ""}`}
          >
            <ChevronIcon dir="right" />
          </span>
        </button>

        {scheduleOpen ? (
          <div className={styles.scheduleBody}>
            {repeating || list?.series_id ? (
              <div className={styles.applyCard}>
                <div
                  className={styles.applySeg}
                  role="group"
                  aria-label="Apply to"
                >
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
                    ? "This day only. Checking off stays per day."
                    : applyScope === "future"
                      ? "This day and later. Checking off stays per day."
                      : "Every linked day. Checking off stays per day."}
                </p>
              </div>
            ) : null}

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

            <div className={styles.repeatBlock}>
              <p className={styles.scheduleSectionLabel}>Repeat</p>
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
            </div>

            {repeatRule === "weekly" ? (
              <div
                className={styles.weekdayRow}
                role="group"
                aria-label="Weekdays"
              >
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
                Repeats on the{" "}
                {ordinal(new Date(`${dueDate}T12:00:00`).getDate())} of each
                month. Shorter months use the last day.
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
                <p className={styles.scheduleHint}>
                  How long should this repeat?
                </p>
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
                    void persistNotify(on, on ? offsets : []);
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
                            const lead = leadMinutesFromOffsets(notifyOffsets);
                            const named = notifyOffsets.filter(
                              (o) => o === "at_due" || o === "1h" || o === "1d",
                            ) as Array<"at_due" | "1h" | "1d">;
                            const nextNamed = named.includes(key)
                              ? named.filter((o) => o !== key)
                              : [...named, key];
                            const merged = withLeadMinutes(nextNamed, lead);
                            const offsets: NotifyOffset[] = merged.length
                              ? merged
                              : ["at_due"];
                            setMetaDirty(true);
                            setNotifyOffsets(offsets);
                            void persistNotify(true, offsets);
                          }}
                        >
                          {label}
                        </button>
                      );
                    })}
                  </div>
                  <MinuteStepper
                    value={leadMinutesFromOffsets(notifyOffsets)}
                    onChange={(minutes) => {
                      const next = withLeadMinutes(notifyOffsets, minutes);
                      const offsets = (
                        next.length ? next : (["at_due"] as NotifyOffset[])
                      ) as NotifyOffset[];
                      setMetaDirty(true);
                      setNotifyOffsets(offsets);
                      queuePersistNotify(true, offsets);
                    }}
                  />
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

      <ChecklistItemList
        items={items}
        canReorder={items.length > 1}
        scheduleItemId={scheduleItemId}
        onToggle={(item) => void toggleItem(item)}
        onEdit={(item, text, commit) => void editItem(item, text, commit)}
        onMove={(next) =>
          setItems(next.map((it, i) => ({ ...it, position: i })))
        }
        onReorder={(next) => void persistOrder(next)}
        onScheduleToggle={setScheduleItemId}
        onScheduleChange={(item, time) => void updateItemSchedule(item, time)}
        onRemove={(itemId) => void removeItem(itemId)}
      />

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
            className={`${styles.scheduleToggle} ${showNewItemDue ? styles.scheduleToggleOn : ""}`}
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
            <span className={styles.scheduleToggleLabel}>Time</span>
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
