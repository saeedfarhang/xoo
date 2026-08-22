import type { Checklist, RepeatRule } from "@/lib/api";

export const NOTIFY_OPTIONS: { key: "at_due" | "1h" | "1d"; label: string }[] = [
  { key: "at_due", label: "At due" },
  { key: "1h", label: "1 hour" },
  { key: "1d", label: "1 day" },
];

export function browserTZ(): string {
  try {
    return Intl.DateTimeFormat().resolvedOptions().timeZone || "UTC";
  } catch {
    return "UTC";
  }
}

export function formatRelative(iso: string): string {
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

export const WEEKDAY_LABELS = [
  "Sun",
  "Mon",
  "Tue",
  "Wed",
  "Thu",
  "Fri",
  "Sat",
] as const;

export const DURATION_PRESETS: { days: number; label: string }[] = [
  { days: 7, label: "1 week" },
  { days: 14, label: "2 weeks" },
  { days: 30, label: "1 month" },
  { days: 90, label: "3 months" },
  { days: 180, label: "6 months" },
  { days: 365, label: "1 year" },
];

export function ordinal(n: number): string {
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

export function formatDueChip(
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

export function formatLeadMinutes(n: number): string {
  if (n <= 0) return "Off";
  if (n < 60) return `${n} min`;
  const h = Math.floor(n / 60);
  const m = n % 60;
  if (m === 0) return h === 1 ? "1 hr" : `${h} hr`;
  return `${h}h ${m}m`;
}

export function formatRepeatBadge(c: Checklist): string | null {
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

export function formatScheduleSummary(opts: {
  dueDate: string;
  repeatRule: RepeatRule;
  weekdays: number[];
  monthDays: number[];
  notifyEnabled: boolean;
}): string {
  const parts: string[] = [];
  if (opts.repeatRule === "daily") {
    parts.push("Daily");
  } else if (opts.repeatRule === "weekly") {
    const labels = opts.weekdays
      .map((d) => WEEKDAY_LABELS[d])
      .filter(Boolean);
    parts.push(labels.length ? `Weekly · ${labels.join(", ")}` : "Weekly");
  } else if (opts.repeatRule === "monthly") {
    if (opts.dueDate) {
      const n = new Date(`${opts.dueDate}T12:00:00`).getDate();
      parts.push(Number.isNaN(n) ? "Monthly" : `Monthly · ${ordinal(n)}`);
    } else {
      parts.push("Monthly");
    }
  } else if (opts.repeatRule === "weekdays") {
    parts.push(
      opts.monthDays.length
        ? `Custom · ${opts.monthDays.join("·")}`
        : "Custom",
    );
  } else if (opts.dueDate) {
    const chip = formatDueChip(opts.dueDate, null);
    if (chip) parts.push(chip);
  }
  if (opts.notifyEnabled) parts.push("Notify");
  return parts.join(" · ");
}

export function localToday(): string {
  const d = new Date();
  const y = d.getFullYear();
  const m = String(d.getMonth() + 1).padStart(2, "0");
  const day = String(d.getDate()).padStart(2, "0");
  return `${y}-${m}-${day}`;
}

export function formatOccLabel(date: string): string {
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

export function formatOccFull(date: string): string {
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
