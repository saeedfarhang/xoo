"use client";

import { useState } from "react";
import { client, type ApplyScope, type Checklist } from "@/lib/api";
import { ActionSheet } from "@/components/ActionSheet";
import { hapticImpact, hapticNotify, hapticSelect } from "@/lib/telegram";
import { collapseChecklists } from "./collapseChecklists";
import { EmptyState } from "./EmptyState";
import {
  formatDueChip,
  formatOccLabel,
  formatRelative,
  formatRepeatBadge,
} from "./format";
import { CheckIcon, CloseIcon, PlusIcon } from "./icons";
import styles from "../AppShell.module.css";

export function ChecklistsList({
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
