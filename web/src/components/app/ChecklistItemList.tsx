"use client";

import { useRef, useState } from "react";
import type { ChecklistItem } from "@/lib/api";
import { hapticSelect } from "@/lib/telegram";
import { formatDueChip } from "./format";
import { CheckIcon, ClockIcon, CloseIcon, GripIcon } from "./icons";
import styles from "../AppShell.module.css";

type Props = {
  items: ChecklistItem[];
  canReorder: boolean;
  scheduleItemId: string | null;
  onToggle: (item: ChecklistItem) => void;
  onEdit: (item: ChecklistItem, text: string, commit: boolean) => void;
  onMove: (next: ChecklistItem[]) => void;
  onReorder: (next: ChecklistItem[]) => void;
  onScheduleToggle: (id: string | null) => void;
  onScheduleChange: (item: ChecklistItem, time: string) => void;
  onRemove: (id: string) => void;
};

function moveItem(
  list: ChecklistItem[],
  fromId: string,
  toId: string,
): ChecklistItem[] {
  const from = list.findIndex((i) => i.id === fromId);
  const to = list.findIndex((i) => i.id === toId);
  if (from < 0 || to < 0 || from === to) return list;
  const next = [...list];
  const [item] = next.splice(from, 1);
  next.splice(to, 0, item);
  return next;
}

export function ChecklistItemList({
  items,
  canReorder,
  scheduleItemId,
  onToggle,
  onEdit,
  onMove,
  onReorder,
  onScheduleToggle,
  onScheduleChange,
  onRemove,
}: Props) {
  const listRef = useRef<HTMLUListElement>(null);
  const itemsRef = useRef(items);
  itemsRef.current = items;
  const originRef = useRef<ChecklistItem[] | null>(null);
  const [dragId, setDragId] = useState<string | null>(null);

  const finishDrag = () => {
    const origin = originRef.current;
    originRef.current = null;
    const current = itemsRef.current;
    setDragId(null);
    if (!origin) return;
    const changed = origin.some((it, i) => it.id !== current[i]?.id);
    if (changed) onReorder(current);
  };

  const onHandlePointerDown = (
    e: React.PointerEvent<HTMLButtonElement>,
    id: string,
  ) => {
    if (!canReorder || e.button !== 0) return;
    e.preventDefault();
    e.currentTarget.setPointerCapture(e.pointerId);
    originRef.current = itemsRef.current;
    setDragId(id);
    onScheduleToggle(null);
    hapticSelect();
  };

  const onHandlePointerMove = (e: React.PointerEvent<HTMLButtonElement>) => {
    if (!dragId || !listRef.current) return;
    const rows = [
      ...listRef.current.querySelectorAll<HTMLElement>("[data-item-id]"),
    ];
    let overId = dragId;
    for (const row of rows) {
      const id = row.dataset.itemId;
      if (!id) continue;
      const box = row.getBoundingClientRect();
      if (e.clientY < box.top + box.height / 2) {
        overId = id;
        break;
      }
      overId = id;
    }
    const next = moveItem(itemsRef.current, dragId, overId);
    if (next !== itemsRef.current) {
      itemsRef.current = next;
      onMove(next);
    }
  };

  return (
    <ul
      ref={listRef}
      className={`${styles.checkList} ${dragId ? styles.checkListDragging : ""}`}
    >
      {items.map((item, index) => {
        const chip = formatDueChip(null, item.due_time);
        const open = scheduleItemId === item.id;
        const dragging = dragId === item.id;
        return (
          <li
            key={item.id}
            data-item-id={item.id}
            className={`${styles.checkRowWrap} ${dragging ? styles.checkRowDragging : ""}`}
          >
            <div className={styles.checkRow}>
              {canReorder ? (
                <button
                  type="button"
                  className={styles.checkGrip}
                  aria-label={`Reorder ${item.text || "item"}`}
                  onPointerDown={(e) => onHandlePointerDown(e, item.id)}
                  onPointerMove={onHandlePointerMove}
                  onPointerUp={finishDrag}
                  onPointerCancel={finishDrag}
                  onKeyDown={(e) => {
                    if (e.key !== "ArrowUp" && e.key !== "ArrowDown") return;
                    if (!e.altKey) return;
                    e.preventDefault();
                    const target = items[index + (e.key === "ArrowUp" ? -1 : 1)];
                    if (!target) return;
                    onReorder(moveItem(items, item.id, target.id));
                    hapticSelect();
                  }}
                >
                  <GripIcon />
                </button>
              ) : null}
              <button
                type="button"
                className={`${styles.checkBox} ${item.done ? styles.checkBoxOn : ""}`}
                onClick={() => onToggle(item)}
                aria-label={item.done ? "Mark incomplete" : "Mark complete"}
                aria-pressed={item.done}
              >
                {item.done ? <CheckIcon /> : null}
              </button>
              <div className={styles.checkBody}>
                <input
                  className={`${styles.checkText} ${item.done ? styles.checkTextDone : ""}`}
                  value={item.text}
                  onChange={(e) => onEdit(item, e.target.value, false)}
                  onBlur={(e) => {
                    onEdit(item, e.target.value, true);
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
                  onScheduleToggle(open ? null : item.id)
                }
                aria-label="Item schedule"
                aria-expanded={open}
              >
                <ClockIcon />
              </button>
              <button
                type="button"
                className={styles.checkDelete}
                onClick={() => onRemove(item.id)}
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
                  onChange={(e) => onScheduleChange(item, e.target.value)}
                  aria-label="Item time"
                />
                {item.due_time ? (
                  <button
                    type="button"
                    className={styles.clearChip}
                    onClick={() => onScheduleChange(item, "")}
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
  );
}
