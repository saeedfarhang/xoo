"use client";

import { useEffect, useRef } from "react";
import type { SeriesMember } from "@/lib/api";
import { formatOccFull, localToday } from "./format";
import { ChevronIcon } from "./icons";
import styles from "../AppShell.module.css";

type Props = {
  members: SeriesMember[];
  skipped: string[];
  currentId: string;
  currentDate?: string | null;
  onOpen: (id: string) => void;
  onRestore: (date: string) => Promise<void>;
};

export function LinkedDayNav({
  members,
  skipped,
  currentId,
  currentDate,
  onOpen,
  onRestore,
}: Props) {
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
