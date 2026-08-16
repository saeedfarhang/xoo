import type { Checklist } from "@/lib/api";
import { localToday } from "./format";

export function collapseChecklists(lists: Checklist[]): Checklist[] {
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
