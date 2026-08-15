"use client";

import styles from "./ActionSheet.module.css";

export type SheetAction = {
  id: string;
  label: string;
  hint?: string;
  danger?: boolean;
};

export function ActionSheet({
  open,
  title,
  message,
  actions,
  cancelLabel = "Cancel",
  onClose,
  onPick,
}: {
  open: boolean;
  title: string;
  message?: string;
  actions: SheetAction[];
  cancelLabel?: string;
  onClose: () => void;
  onPick: (id: string) => void;
}) {
  if (!open) return null;
  return (
    <div className={styles.overlay} role="presentation" onClick={onClose}>
      <div
        className={styles.sheet}
        role="dialog"
        aria-modal="true"
        aria-labelledby="sheet-title"
        onClick={(e) => e.stopPropagation()}
      >
        <h3 id="sheet-title" className={styles.title}>
          {title}
        </h3>
        {message ? <p className={styles.message}>{message}</p> : null}
        <div className={styles.actions}>
          {actions.map((a) => (
            <button
              key={a.id}
              type="button"
              className={`${styles.action} ${a.danger ? styles.danger : ""}`}
              onClick={() => onPick(a.id)}
            >
              <span>{a.label}</span>
              {a.hint ? <small>{a.hint}</small> : null}
            </button>
          ))}
        </div>
        <button type="button" className={styles.cancel} onClick={onClose}>
          {cancelLabel}
        </button>
      </div>
    </div>
  );
}
