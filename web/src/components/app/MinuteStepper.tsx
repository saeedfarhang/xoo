"use client";

import { useEffect, useRef } from "react";
import { NOTIFY_LEAD_MAX, NOTIFY_LEAD_STEP } from "@/lib/api";
import { hapticSelect } from "@/lib/telegram";
import { formatLeadMinutes } from "./format";
import styles from "../AppShell.module.css";

type Props = {
  value: number;
  onChange: (n: number) => void;
};

export function MinuteStepper({ value, onChange }: Props) {
  const valueRef = useRef(value);
  valueRef.current = value;
  const delayRef = useRef<number | null>(null);
  const holdRef = useRef<number | null>(null);

  const stopHold = () => {
    if (delayRef.current != null) window.clearTimeout(delayRef.current);
    if (holdRef.current != null) window.clearInterval(holdRef.current);
    delayRef.current = null;
    holdRef.current = null;
  };

  const bump = (dir: -1 | 1) => {
    const cur = valueRef.current;
    let next =
      cur === 0 && dir === 1 ? NOTIFY_LEAD_STEP : cur + dir * NOTIFY_LEAD_STEP;
    next = Math.min(NOTIFY_LEAD_MAX, Math.max(0, next));
    if (next === cur) return;
    valueRef.current = next;
    onChange(next);
    hapticSelect();
  };

  const startHold = (dir: -1 | 1) => {
    stopHold();
    bump(dir);
    delayRef.current = window.setTimeout(() => {
      holdRef.current = window.setInterval(() => bump(dir), 85);
    }, 360);
  };

  useEffect(() => stopHold, []);

  return (
    <div className={styles.leadRow}>
      <div className={styles.leadCopy}>
        <strong>Minutes before</strong>
        <span>Telegram ping ahead of due time</span>
      </div>
      <div
        className={styles.stepper}
        role="group"
        aria-label="Minutes before due"
      >
        <button
          type="button"
          className={styles.stepperBtn}
          aria-label="Fewer minutes"
          disabled={value <= 0}
          onPointerDown={(e) => {
            if (e.button !== 0) return;
            e.preventDefault();
            e.currentTarget.setPointerCapture(e.pointerId);
            startHold(-1);
          }}
          onPointerUp={stopHold}
          onPointerCancel={stopHold}
        >
          −
        </button>
        <span
          className={`${styles.stepperVal} ${value > 0 ? styles.stepperValOn : ""}`}
          aria-live="polite"
        >
          {formatLeadMinutes(value)}
        </span>
        <button
          type="button"
          className={styles.stepperBtn}
          aria-label="More minutes"
          disabled={value >= NOTIFY_LEAD_MAX}
          onPointerDown={(e) => {
            if (e.button !== 0) return;
            e.preventDefault();
            e.currentTarget.setPointerCapture(e.pointerId);
            startHold(1);
          }}
          onPointerUp={stopHold}
          onPointerCancel={stopHold}
        >
          +
        </button>
      </div>
    </div>
  );
}
